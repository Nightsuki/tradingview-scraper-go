package tradingview

import (
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"
)

const (
	defaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"
	defaultOrigin    = "https://www.tradingview.com"
)

// Client is the high-level entry point.
//
// Zero value is usable for anonymous scanner queries and anonymous OHLC
// streaming. For authenticated endpoints (saved watchlists, alerts, ideas
// you wrote), populate Cookies with a Cookie header value from a logged-in
// browser session.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Cookies, when set, is sent verbatim as the "Cookie" header on every
	// REST call. Format: "k1=v1; k2=v2; ...". Leave empty for anonymous use.
	Cookies string
}

// NewClient returns a Client with a sane default HTTP transport and a
// cookie jar. The jar is not strictly needed for the current endpoints
// (all auth flows through the explicit Cookies field), but it keeps the
// Client well-behaved if a future endpoint sets cookies on a 302.
func NewClient() *Client {
	jar, _ := cookiejar.New(nil)
	return &Client{
		HTTP: &http.Client{
			Timeout: 30 * time.Second,
			Jar:     jar,
		},
		UserAgent: defaultUserAgent,
	}
}

// applyHeaders sets the headers TradingView's edge expects on every REST call.
func (c *Client) applyHeaders(req *http.Request) {
	ua := c.UserAgent
	if ua == "" {
		ua = defaultUserAgent
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Origin", defaultOrigin)
	req.Header.Set("Referer", defaultOrigin+"/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if c.Cookies != "" {
		req.Header.Set("Cookie", strings.TrimSpace(c.Cookies))
	}
}
