package feed

import (
	"net"
	"net/url"
	"testing"
)

func TestUnsafeIP(t *testing.T) {
	t.Parallel()
	unsafe := []string{"127.0.0.1", "10.0.0.1", "192.168.1.10", "::1", "169.254.1.1"}
	for _, value := range unsafe {
		if !unsafeIP(net.ParseIP(value)) {
			t.Errorf("expected %s to be unsafe", value)
		}
	}
	if unsafeIP(net.ParseIP("1.1.1.1")) {
		t.Error("expected a public address to be allowed")
	}
}

func TestDiscoverFeedURL(t *testing.T) {
	t.Parallel()
	base, _ := url.Parse("https://example.com/blog/")
	discovered, err := discoverFeedURL([]byte(`
		<html><head><link rel="alternate" type="application/atom+xml" href="../feed.xml"></head></html>
	`), base)
	if err != nil {
		t.Fatal(err)
	}
	if discovered.String() != "https://example.com/feed.xml" {
		t.Fatalf("unexpected discovery URL: %s", discovered)
	}
}

func TestPlainText(t *testing.T) {
	t.Parallel()
	got := plainText("<article><h1>Hello</h1><p>quiet <strong>web</strong></p></article>")
	if got != "Hello quiet web" {
		t.Fatalf("unexpected plain text: %q", got)
	}
}
