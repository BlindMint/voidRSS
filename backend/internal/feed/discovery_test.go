package feed

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"voidrss/internal/config"
)

const emptyTestFeed = `<?xml version="1.0"?><rss version="2.0"><channel><title>Empty news</title><link>https://example.com</link><description>News</description></channel></rss>`

func TestValidateSubscription(t *testing.T) {
	for _, test := range []struct {
		name, input, target, page string
		wantError                 bool
	}{
		{"direct empty feed", "/rss.xml", "/rss.xml", "", false},
		{"advertised relative feed", "/blog/", "/blog/custom.xml", `<link rel="alternate" type="application/rss+xml" href="custom.xml">`, false},
		{"second advertised feed", "/", "/good.xml", `<link rel="alternate" type="application/rss+xml" href="bad.xml"><link rel="alternate" type="application/rss+xml" href="good.xml">`, false},
		{"common subdirectory", "/blog", "/blog/atom.xml", "<html>News</html>", false},
		{"common root", "/blog", "/index.xml", "<html>News</html>", false},
		{"wordpress query", "/", "/?feed=rss2", "<html>News</html>", false},
		{"invalid website", "/", "", "<html>No feed</html>", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.RequestURI() == test.target {
					_, _ = io.WriteString(w, emptyTestFeed)
					return
				}
				if r.URL.RequestURI() == test.input {
					_, _ = io.WriteString(w, test.page)
					return
				}
				http.NotFound(w, r)
			}))
			defer server.Close()
			f := NewFetcher(config.Config{AllowPrivateURLs: true, FetchWorkers: 1, PerHostLimit: 1}, nil, slog.Default())
			got, err := f.ValidateSubscription(context.Background(), server.URL+test.input)
			if test.wantError {
				if err == nil {
					t.Fatal("accepted a website without a feed")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.URL != server.URL+test.target || got.Title != "Empty news" || got.Count != 0 {
				t.Fatalf("unexpected result: %+v", got)
			}
		})
	}
}

func TestDiscoveryProtectsPrivateTargets(t *testing.T) {
	f := NewFetcher(config.Config{FetchWorkers: 1, PerHostLimit: 1}, nil, slog.Default())
	if _, err := f.ValidateSubscription(context.Background(), "http://127.0.0.1/feed"); err == nil {
		t.Fatal("accepted private target")
	}
	target, _ := url.Parse("http://127.0.0.1/feed")
	if _, _, err := f.discoveryResponse(context.Background(), target); err == nil {
		t.Fatal("accepted private discovery candidate")
	}
}

func TestDiscoveryCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f := NewFetcher(config.Config{AllowPrivateURLs: true}, nil, slog.Default())
	if _, err := f.ValidateSubscription(ctx, "https://example.com"); err == nil {
		t.Fatal("ignored cancellation")
	}
}
