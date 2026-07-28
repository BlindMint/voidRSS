package feed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"codeberg.org/readeck/go-readability/v2"
	"github.com/microcosm-cc/bluemonday"
	"github.com/mmcdole/gofeed"
	"golang.org/x/net/html"

	"voidrss/internal/config"
	"voidrss/internal/store"
)

const maxFeedBytes = 16 << 20
const maxArticleBytes = 12 << 20

type Fetcher struct {
	cfg        config.Config
	store      *store.Store
	logger     *slog.Logger
	client     *http.Client
	sanitizer  *bluemonday.Policy
	hostMu     sync.Mutex
	hostLimits map[string]chan struct{}
}

func NewFetcher(cfg config.Config, repository *store.Store, logger *slog.Logger) *Fetcher {
	fetcher := &Fetcher{
		cfg:        cfg,
		store:      repository,
		logger:     logger,
		sanitizer:  bluemonday.UGCPolicy(),
		hostLimits: make(map[string]chan struct{}),
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// Feed targets are resolved and dialed directly so a process-level proxy cannot
	// bypass address validation. Explicit proxy support needs its own trust model.
	transport.Proxy = nil
	transport.DialContext = fetcher.safeDialContext
	transport.MaxIdleConns = cfg.FetchWorkers * 2
	transport.MaxIdleConnsPerHost = cfg.PerHostLimit
	transport.ResponseHeaderTimeout = 20 * time.Second
	transport.IdleConnTimeout = 90 * time.Second
	fetcher.client = &http.Client{
		Transport: transport,
		Timeout:   45 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return fetcher.validateURL(req.URL)
		},
	}
	return fetcher
}

func (f *Fetcher) Fetch(ctx context.Context, feedID int64) error {
	subscription, err := f.store.Feed(ctx, feedID)
	if err != nil {
		return err
	}
	return f.FetchFeed(ctx, subscription)
}

func (f *Fetcher) FetchImage(ctx context.Context, rawURL string) ([]byte, string, error) {
	imageURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, "", errors.New("image has an invalid URL")
	}
	if err := f.validateURL(imageURL); err != nil {
		return nil, "", err
	}
	release := f.acquireHost(imageURL.Hostname())
	defer release()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL.String(), nil)
	if err != nil {
		return nil, "", err
	}
	request.Header.Set("User-Agent", "VoidRSS/0.1 (+https://github.com/voidrss/voidrss)")
	request.Header.Set("Accept", "image/png, image/jpeg, image/webp, image/gif, image/x-icon")
	response, err := f.client.Do(request)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, "", fmt.Errorf("image server returned %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > 1<<20 {
		return nil, "", errors.New("image exceeds 1 MiB limit")
	}
	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "image/x-icon":
	default:
		return nil, "", errors.New("unsupported image type")
	}
	return data, contentType, nil
}

func (f *Fetcher) Extract(ctx context.Context, articleID int64) (store.Article, error) {
	article, err := f.store.Article(ctx, articleID)
	if err != nil {
		return store.Article{}, err
	}
	pageURL, err := url.Parse(article.URL)
	if err != nil {
		return store.Article{}, errors.New("article has an invalid URL")
	}
	if err := f.validateURL(pageURL); err != nil {
		return store.Article{}, err
	}
	release := f.acquireHost(pageURL.Hostname())
	defer release()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL.String(), nil)
	if err != nil {
		return store.Article{}, err
	}
	request.Header.Set("User-Agent", "VoidRSS/0.1 (+https://github.com/voidrss/voidrss)")
	request.Header.Set("Accept", "text/html, application/xhtml+xml;q=0.9, */*;q=0.2")
	response, err := f.client.Do(request)
	if err != nil {
		_ = f.store.SetExtractedContent(ctx, articleID, "", 0, "failed")
		return store.Article{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_ = f.store.SetExtractedContent(ctx, articleID, "", 0, "failed")
		return store.Article{}, fmt.Errorf("article server returned %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxArticleBytes+1))
	if err != nil {
		_ = f.store.SetExtractedContent(ctx, articleID, "", 0, "failed")
		return store.Article{}, err
	}
	if len(body) > maxArticleBytes {
		_ = f.store.SetExtractedContent(ctx, articleID, "", 0, "failed")
		return store.Article{}, errors.New("article exceeds 12 MiB limit")
	}
	extracted, err := readability.FromReader(strings.NewReader(string(body)), response.Request.URL)
	if err != nil {
		_ = f.store.SetExtractedContent(ctx, articleID, "", 0, "failed")
		return store.Article{}, fmt.Errorf("extract readable content: %w", err)
	}
	var extractedHTML strings.Builder
	if err := extracted.RenderHTML(&extractedHTML); err != nil {
		_ = f.store.SetExtractedContent(ctx, articleID, "", 0, "failed")
		return store.Article{}, fmt.Errorf("render readable content: %w", err)
	}
	content := f.sanitizer.Sanitize(extractedHTML.String())
	words := len(strings.Fields(plainText(content)))
	minutes := (words + 224) / 225
	if strings.TrimSpace(content) == "" {
		_ = f.store.SetExtractedContent(ctx, articleID, "", 0, "failed")
		return store.Article{}, errors.New("no readable content found")
	}
	if err := f.store.SetExtractedContent(ctx, articleID, content, minutes, "ready"); err != nil {
		return store.Article{}, err
	}
	return f.store.Article(ctx, articleID)
}

func (f *Fetcher) FetchFeed(ctx context.Context, subscription store.Feed) error {
	if subscription.WebFeed != nil {
		return f.fetchWebFeed(ctx, subscription)
	}
	started := time.Now()
	result := store.FeedFetchResult{CheckedAt: started.UnixMilli()}
	defer func() {
		result.DurationMS = time.Since(started).Milliseconds()
		if err := f.store.CompleteFetch(context.WithoutCancel(ctx), subscription.ID, result); err != nil {
			f.logger.Error("record feed fetch", "feed_id", subscription.ID, "error", err)
		}
	}()

	targetURL := subscription.URL
	if subscription.SelfURL != "" {
		targetURL = subscription.SelfURL
	}
	parsedURL, err := url.Parse(targetURL)
	if err != nil {
		result.Error = "invalid feed URL"
		return errors.New(result.Error)
	}
	if err := f.validateURL(parsedURL); err != nil {
		result.Error = err.Error()
		return err
	}
	release := f.acquireHost(parsedURL.Hostname())
	defer release()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		result.Error = err.Error()
		return err
	}
	request.Header.Set("User-Agent", "VoidRSS/0.1 (+https://github.com/voidrss/voidrss)")
	request.Header.Set("Accept", "application/atom+xml, application/rss+xml, application/feed+json, application/xml, text/xml;q=0.9, */*;q=0.2")
	if subscription.ETag != "" {
		request.Header.Set("If-None-Match", subscription.ETag)
	}
	if subscription.LastModified != "" {
		request.Header.Set("If-Modified-Since", subscription.LastModified)
	}
	response, err := f.client.Do(request)
	if err != nil {
		result.Error = friendlyFetchError(err)
		return err
	}
	defer response.Body.Close()
	result.StatusCode = response.StatusCode
	result.ETag = response.Header.Get("ETag")
	result.LastModified = response.Header.Get("Last-Modified")
	feedBaseURL := response.Request.URL

	if response.StatusCode == http.StatusNotModified {
		result.NotModified = true
		result.NextFetchAt = nextFetch(subscription, false)
		return nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		result.Error = "feed server returned " + response.Status
		return errors.New(result.Error)
	}

	limited := io.LimitReader(response.Body, maxFeedBytes+1)
	body, err := io.ReadAll(limited)
	if err != nil {
		result.Error = "read feed response: " + err.Error()
		return err
	}
	result.Bytes = int64(len(body))
	if len(body) > maxFeedBytes {
		result.Error = "feed exceeds 16 MiB limit"
		return errors.New(result.Error)
	}
	parsed, err := gofeed.NewParser().Parse(strings.NewReader(string(body)))
	if err != nil {
		discovered, discoveryErr := discoverFeedURL(body, response.Request.URL)
		if discoveryErr != nil {
			result.Error = "parse feed: " + err.Error()
			return err
		}
		if validateErr := f.validateURL(discovered); validateErr != nil {
			result.Error = validateErr.Error()
			return validateErr
		}
		discoveryRequest, requestErr := http.NewRequestWithContext(
			ctx, http.MethodGet, discovered.String(), nil,
		)
		if requestErr != nil {
			result.Error = requestErr.Error()
			return requestErr
		}
		discoveryRequest.Header.Set("User-Agent", request.Header.Get("User-Agent"))
		discoveryRequest.Header.Set("Accept", request.Header.Get("Accept"))
		discoveryResponse, fetchErr := f.client.Do(discoveryRequest)
		if fetchErr != nil {
			result.Error = friendlyFetchError(fetchErr)
			return fetchErr
		}
		defer discoveryResponse.Body.Close()
		result.StatusCode = discoveryResponse.StatusCode
		if discoveryResponse.StatusCode < 200 || discoveryResponse.StatusCode >= 300 {
			result.Error = "discovered feed returned " + discoveryResponse.Status
			return errors.New(result.Error)
		}
		discoveredBody, readErr := io.ReadAll(io.LimitReader(discoveryResponse.Body, maxFeedBytes+1))
		if readErr != nil {
			result.Error = "read discovered feed: " + readErr.Error()
			return readErr
		}
		if len(discoveredBody) > maxFeedBytes {
			result.Error = "feed exceeds 16 MiB limit"
			return errors.New(result.Error)
		}
		result.Bytes += int64(len(discoveredBody))
		result.ETag = discoveryResponse.Header.Get("ETag")
		result.LastModified = discoveryResponse.Header.Get("Last-Modified")
		result.SelfURL = discovered.String()
		feedBaseURL = discoveryResponse.Request.URL
		parsed, err = gofeed.NewParser().Parse(strings.NewReader(string(discoveredBody)))
		if err != nil {
			result.Error = "parse discovered feed: " + err.Error()
			return err
		}
	}
	result.Title = strings.TrimSpace(parsed.Title)
	result.Description = truncate(plainText(parsed.Description), 1000)
	result.SiteURL = resolveURL(feedBaseURL, parsed.Link)
	if parsed.FeedLink != "" {
		if self, parseErr := url.Parse(parsed.FeedLink); parseErr == nil {
			result.SelfURL = feedBaseURL.ResolveReference(self).String()
		}
	} else if result.SelfURL == "" {
		result.SelfURL = subscription.URL
	}
	if parsed.Image != nil {
		result.IconURL = resolveURL(feedBaseURL, parsed.Image.URL)
	}
	if result.IconURL == "" && result.SiteURL != "" {
		if site, parseErr := url.Parse(result.SiteURL); parseErr == nil &&
			(site.Scheme == "http" || site.Scheme == "https") && site.Hostname() != "" {
			result.IconURL = (&url.URL{
				Scheme: site.Scheme,
				Host:   site.Host,
				Path:   "/favicon.ico",
			}).String()
		}
	}

	for _, item := range parsed.Items {
		input := f.articleInput(subscription.ID, item, feedBaseURL, started)
		upsert, upsertErr := f.store.UpsertArticle(ctx, input)
		if upsertErr != nil {
			result.Error = "store article: " + upsertErr.Error()
			return upsertErr
		}
		if upsert.Created {
			result.NewArticles++
		}
		if upsert.Updated {
			result.Updated++
		}
	}
	result.NextFetchAt = nextFetch(subscription, result.NewArticles > 0)
	return nil
}

func (f *Fetcher) articleInput(
	feedID int64,
	item *gofeed.Item,
	baseURL *url.URL,
	fetchedAt time.Time,
) store.ArticleInput {
	content := item.Content
	if strings.TrimSpace(content) == "" {
		content = item.Description
	}
	content = f.sanitizer.Sanitize(content)
	text := plainText(content)
	summary := truncate(plainText(item.Description), 420)
	if summary == "" {
		summary = truncate(text, 420)
	}
	author := ""
	if item.Author != nil {
		author = strings.TrimSpace(item.Author.Name)
	}
	if author == "" && len(item.Authors) > 0 && item.Authors[0] != nil {
		author = strings.TrimSpace(item.Authors[0].Name)
	}
	var published *int64
	if item.PublishedParsed != nil {
		value := item.PublishedParsed.UnixMilli()
		published = &value
	} else if item.UpdatedParsed != nil {
		value := item.UpdatedParsed.UnixMilli()
		published = &value
	}
	sortAt := fetchedAt.UnixMilli()
	if published != nil {
		sortAt = *published
	}
	itemURL := resolveURL(baseURL, item.Link)
	externalID := strings.TrimSpace(item.GUID)
	if externalID == "" {
		externalID = itemURL
	}
	if externalID == "" {
		sum := sha256.Sum256([]byte(item.Title + "\x00" + strconv.FormatInt(sortAt, 10) + "\x00" + text))
		externalID = "hash:" + hex.EncodeToString(sum[:])
	}
	canonical := strings.Join([]string{
		externalID, itemURL, item.Title, author, content, summary,
		strings.Join(item.Categories, "\x1f"), strconv.FormatInt(sortAt, 10),
	}, "\x00")
	hash := sha256.Sum256([]byte(canonical))
	aliases := append([]string(nil), item.Links...)
	aliases = append(aliases, itemURL)
	enclosures := make([]store.EnclosureInput, 0, len(item.Enclosures))
	for _, enclosure := range item.Enclosures {
		if enclosure == nil {
			continue
		}
		size, _ := strconv.ParseInt(enclosure.Length, 10, 64)
		enclosures = append(enclosures, store.EnclosureInput{
			URL: resolveURL(baseURL, enclosure.URL), MIMEType: enclosure.Type, Size: size,
		})
	}
	thumbnail := ""
	if item.Image != nil {
		thumbnail = resolveURL(baseURL, item.Image.URL)
	}
	words := len(strings.Fields(text))
	readingMinutes := (words + 224) / 225
	if words == 0 {
		readingMinutes = 0
	}
	return store.ArticleInput{
		FeedID:             feedID,
		ExternalID:         externalID,
		Aliases:            aliases,
		URL:                itemURL,
		Title:              strings.TrimSpace(item.Title),
		Author:             author,
		ContentHTML:        content,
		PlainText:          text,
		Summary:            summary,
		ThumbnailURL:       thumbnail,
		PublishedAt:        published,
		SortAt:             sortAt,
		FetchedAt:          fetchedAt.UnixMilli(),
		ContentHash:        hex.EncodeToString(hash[:]),
		ReadingTimeMinutes: readingMinutes,
		Enclosures:         enclosures,
		SourceTags:         item.Categories,
	}
}

func (f *Fetcher) acquireHost(host string) func() {
	f.hostMu.Lock()
	limit, exists := f.hostLimits[host]
	if !exists {
		limit = make(chan struct{}, f.cfg.PerHostLimit)
		f.hostLimits[host] = limit
	}
	f.hostMu.Unlock()
	limit <- struct{}{}
	return func() { <-limit }
}

func (f *Fetcher) validateURL(value *url.URL) error {
	if value.Scheme != "http" && value.Scheme != "https" {
		return errors.New("feed URL must use HTTP or HTTPS")
	}
	if value.Hostname() == "" || value.User != nil {
		return errors.New("feed URL has an invalid host")
	}
	if f.cfg.AllowPrivateURLs {
		return nil
	}
	if ip := net.ParseIP(value.Hostname()); ip != nil && unsafeIP(ip) {
		return errors.New("feed URL resolves to a private or reserved address")
	}
	return nil
}

func (f *Fetcher) safeDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	var lastErr error
	for _, address := range addresses {
		if !f.cfg.AllowPrivateURLs && unsafeIP(address.IP) {
			lastErr = errors.New("feed host resolves to a private or reserved address")
			continue
		}
		connection, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(address.IP.String(), port))
		if dialErr == nil {
			return connection, nil
		}
		lastErr = dialErr
	}
	if lastErr == nil {
		lastErr = errors.New("feed host has no usable addresses")
	}
	return nil, lastErr
}

func unsafeIP(ip net.IP) bool {
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() ||
		ip.IsMulticast() || ip.IsLinkLocalMulticast() || ip.IsLinkLocalUnicast()
}

func nextFetch(subscription store.Feed, hadNew bool) int64 {
	interval := time.Duration(subscription.RefreshIntervalSeconds) * time.Second
	if interval < 15*time.Minute {
		interval = 15 * time.Minute
	}
	if hadNew && interval > 30*time.Minute {
		interval = 30 * time.Minute
	}
	return time.Now().Add(interval).UnixMilli()
}

func plainText(markup string) string {
	root, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return strings.TrimSpace(markup)
	}
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			builder.WriteString(node.Data)
			builder.WriteByte(' ')
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return strings.Join(strings.Fields(builder.String()), " ")
}

func truncate(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + "…"
}

func friendlyFetchError(err error) string {
	var netError net.Error
	if errors.As(err, &netError) && netError.Timeout() {
		return "feed request timed out"
	}
	return fmt.Sprintf("feed request failed: %v", err)
}

func resolveURL(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if base == nil {
		return parsed.String()
	}
	return base.ResolveReference(parsed).String()
}

func discoverFeedURL(document []byte, base *url.URL) (*url.URL, error) {
	root, err := html.Parse(strings.NewReader(string(document)))
	if err != nil {
		return nil, errors.New("website does not advertise a feed")
	}
	var found string
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if found != "" {
			return
		}
		if node.Type == html.ElementNode && strings.EqualFold(node.Data, "link") {
			var rel, mediaType, href string
			for _, attribute := range node.Attr {
				switch strings.ToLower(attribute.Key) {
				case "rel":
					rel = strings.ToLower(attribute.Val)
				case "type":
					mediaType = strings.ToLower(attribute.Val)
				case "href":
					href = attribute.Val
				}
			}
			isFeedType := strings.Contains(mediaType, "rss") ||
				strings.Contains(mediaType, "atom") ||
				strings.Contains(mediaType, "feed+json")
			if strings.Contains(rel, "alternate") && isFeedType && href != "" {
				found = href
				return
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	if found == "" {
		return nil, errors.New("website does not advertise a feed")
	}
	discovered, err := url.Parse(found)
	if err != nil {
		return nil, errors.New("website advertises an invalid feed URL")
	}
	return base.ResolveReference(discovered), nil
}
