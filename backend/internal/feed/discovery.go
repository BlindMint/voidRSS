package feed

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
	"golang.org/x/net/html"
)

// ValidatedFeed describes a parsed subscription before anything is persisted.
type ValidatedFeed struct {
	URL   string
	Title string
	Count int
}

func commonFeedURLs(base *url.URL) []*url.URL {
	paths := []string{"feed", "rss", "atom", "feed.xml", "rss.xml", "atom.xml", "index.xml", "rss2.xml", "feed/rss", "feed/atom", "feeds/posts/default", "feed.json", "index.rss", "index.atom", "?feed=rss2", "?feed=atom"}
	var result []*url.URL
	directories := []string{strings.TrimRight(base.Path, "/") + "/"}
	if directories[0] != "/" {
		directories = append(directories, "/")
	}
	for _, directory := range directories {
		for _, path := range paths {
			candidate := *base
			candidate.Path = directory
			candidate.RawPath, candidate.RawQuery, candidate.Fragment = "", "", ""
			reference, _ := url.Parse(path)
			result = append(result, candidate.ResolveReference(reference))
		}
	}
	return result
}

func advertisedFeedURLs(body []byte, base *url.URL) []*url.URL {
	root, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return nil
	}
	var result []*url.URL
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if len(result) >= 16 {
			return
		}
		if node.Type == html.ElementNode && strings.EqualFold(node.Data, "link") {
			var rel, kind, href string
			for _, attr := range node.Attr {
				switch strings.ToLower(attr.Key) {
				case "rel":
					rel = strings.ToLower(attr.Val)
				case "type":
					kind = strings.ToLower(attr.Val)
				case "href":
					href = attr.Val
				}
			}
			if strings.Contains(" "+rel+" ", " alternate ") && href != "" && (strings.Contains(kind, "rss") || strings.Contains(kind, "atom") || strings.Contains(kind, "feed+json")) {
				if target, err := url.Parse(href); err == nil {
					result = append(result, base.ResolveReference(target))
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return result
}

// ValidateSubscription uses the same protected HTTP client as scheduled fetches.
// Discovery is bounded to 25 seconds, 49 candidates, and 16 MiB per response.
func (f *Fetcher) ValidateSubscription(ctx context.Context, rawURL string) (ValidatedFeed, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	initial, err := url.Parse(rawURL)
	if err != nil {
		return ValidatedFeed{}, errors.New("Enter a valid HTTP or HTTPS URL.")
	}
	if err := f.validateURL(initial); err != nil {
		return ValidatedFeed{}, err
	}
	queue := []*url.URL{initial}
	seen := make(map[string]bool)
	for attempts := 0; len(queue) > 0 && attempts < 49; {
		if ctx.Err() != nil {
			return ValidatedFeed{}, errors.New("Feed checking timed out. Try a direct feed URL or try again.")
		}
		target := queue[0]
		queue = queue[1:]
		target.Fragment = ""
		if seen[target.String()] {
			continue
		}
		seen[target.String()] = true
		attempts++
		body, finalURL, fetchErr := f.discoveryResponse(ctx, target)
		if fetchErr == nil {
			if parsed, parseErr := gofeed.NewParser().Parse(strings.NewReader(string(body))); parseErr == nil {
				return ValidatedFeed{URL: finalURL.String(), Title: strings.TrimSpace(parsed.Title), Count: len(parsed.Items)}, nil
			}
		}
		if attempts == 1 {
			if fetchErr != nil && body == nil {
				return ValidatedFeed{}, errors.New("Couldn’t reach this site. Check the URL or try again.")
			}
			if finalURL == nil {
				finalURL = initial
			}
			queue = append(queue, advertisedFeedURLs(body, finalURL)...)
			queue = append(queue, commonFeedURLs(finalURL)...)
		}
	}
	return ValidatedFeed{}, errors.New("No valid RSS, Atom, or JSON feed found. Try a direct feed URL.")
}

func (f *Fetcher) discoveryResponse(ctx context.Context, target *url.URL) ([]byte, *url.URL, error) {
	if err := f.validateURL(target); err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	request.Header.Set("User-Agent", "VoidRSS/0.1 (+https://github.com/voidrss/voidrss)")
	request.Header.Set("Accept", "application/atom+xml, application/rss+xml, application/feed+json, application/xml, text/html;q=0.9")
	response, err := f.client.Do(request)
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxFeedBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(body) > maxFeedBytes {
		return nil, nil, errors.New("Feed exceeds 16 MiB limit.")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return []byte{}, response.Request.URL, errors.New("Site returned an unsuccessful response.")
	}
	return body, response.Request.URL, nil
}
