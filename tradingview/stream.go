package tradingview

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const (
	streamURL    = "wss://data.tradingview.com/socket.io/websocket?from=screener%2F"
	anonAuthToken = "unauthorized_user_token"
)

// Resolution maps a logical timeframe to the string TV expects in
// create_series.
type Resolution string

const (
	Res1m  Resolution = "1"
	Res5m  Resolution = "5"
	Res15m Resolution = "15"
	Res30m Resolution = "30"
	Res1h  Resolution = "60"
	Res2h  Resolution = "120"
	Res4h  Resolution = "240"
	Res1D  Resolution = "1D"
	Res1W  Resolution = "1W"
	Res1Mo Resolution = "1M"
)

// Bar is one OHLCV candle.
type Bar struct {
	Time   time.Time
	Open   float64
	High   float64
	Low    float64
	Close  float64
	Volume float64
}

// StreamConfig configures a single OHLC subscription.
type StreamConfig struct {
	// ExchangeSymbol must be EXCHANGE:SYMBOL (e.g. NASDAQ:NVDA).
	ExchangeSymbol string
	// Resolution selects the candle timeframe. Default Res1D.
	Resolution Resolution
	// Bars is how many historical candles to request. Default 300.
	Bars int
	// Adjustment is splits|dividends|none. Default "splits".
	Adjustment string
	// JWTToken authenticates the WS session. Leave empty for anonymous —
	// anonymous gives full historical OHLC on US equities.
	JWTToken string
}

// historicalBars subscribes, drains the timescale_update packet, and closes.
//
// Implementation note: TV chunks history into multiple `timescale_update`
// frames. We accumulate until we either see `series_completed` or hit the
// requested bar count.
func (c *Client) historicalBars(ctx context.Context, cfg StreamConfig) ([]Bar, error) {
	if cfg.Resolution == "" {
		cfg.Resolution = Res1D
	}
	if cfg.Bars <= 0 {
		cfg.Bars = 300
	}
	if cfg.Adjustment == "" {
		cfg.Adjustment = "splits"
	}
	if _, _, err := splitExchangeSymbol(cfg.ExchangeSymbol); err != nil {
		return nil, err
	}

	conn, err := c.dialStream(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	quoteSession := generateSession("qs_")
	chartSession := generateSession("cs_")

	auth := cfg.JWTToken
	if auth == "" {
		auth = anonAuthToken
	}

	resolveSymbol := mustJSON(map[string]string{
		"adjustment": cfg.Adjustment,
		"symbol":     cfg.ExchangeSymbol,
	})

	sends := [][2]any{
		{"set_auth_token", []any{auth}},
		{"set_locale", []any{"en", "US"}},
		{"chart_create_session", []any{chartSession, ""}},
		{"quote_create_session", []any{quoteSession}},
		{"quote_set_fields", append([]any{quoteSession}, quoteFieldsAny()...)},
		{"quote_add_symbols", []any{quoteSession, "=" + resolveSymbol}},
		{"resolve_symbol", []any{chartSession, "sds_sym_1", "=" + resolveSymbol}},
		{"create_series", []any{chartSession, "sds_1", "s1", "sds_sym_1", string(cfg.Resolution), cfg.Bars, ""}},
	}

	for _, m := range sends {
		fn := m[0].(string)
		params := m[1].([]any)
		if err := writeMessage(conn, fn, params...); err != nil {
			return nil, err
		}
	}

	bars, err := readBars(ctx, conn, cfg.Bars)
	if err != nil {
		return nil, err
	}
	return bars, nil
}

// History fetches `cfg.Bars` historical OHLC candles for cfg.ExchangeSymbol.
// One TCP connection per call. For long-running pulls across many symbols
// re-use this in a worker pool — TV will rate-limit ~5 concurrent sessions
// per IP / cookie.
func (c *Client) History(ctx context.Context, cfg StreamConfig) ([]Bar, error) {
	return c.historicalBars(ctx, cfg)
}

// dialStream opens an authenticated WebSocket to TV's chart server. The
// cookie jar / Cookies field is sent verbatim as a Cookie header, but
// anonymous access is supported for OHLC.
func (c *Client) dialStream(ctx context.Context) (*websocket.Conn, error) {
	headers := http.Header{}
	headers.Set("User-Agent", c.uaOrDefault())
	headers.Set("Origin", defaultOrigin)
	if c.Cookies != "" {
		headers.Set("Cookie", strings.TrimSpace(c.Cookies))
	}
	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = 15 * time.Second
	conn, resp, err := dialer.DialContext(ctx, streamURL, headers)
	if err != nil {
		extra := ""
		if resp != nil {
			extra = fmt.Sprintf(" (status=%d)", resp.StatusCode)
		}
		return nil, fmt.Errorf("tradingview: dial stream%s: %w", extra, err)
	}
	return conn, nil
}

func (c *Client) uaOrDefault() string {
	if c.UserAgent != "" {
		return c.UserAgent
	}
	return defaultUserAgent
}

func writeMessage(conn *websocket.Conn, fn string, params ...any) error {
	body, err := BuildMessage(fn, params...)
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.TextMessage, []byte(Encode(body)))
}

func readBars(ctx context.Context, conn *websocket.Conn, want int) ([]Bar, error) {
	deadline, hasDeadline := ctx.Deadline()
	if !hasDeadline {
		deadline = time.Now().Add(30 * time.Second)
	}
	_ = conn.SetReadDeadline(deadline)

	var bars []Bar
	seenCompleted := false
	for !seenCompleted {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		_, payload, err := conn.ReadMessage()
		if err != nil {
			return nil, fmt.Errorf("tradingview: read: %w", err)
		}
		frames, err := SplitFrames(string(payload))
		if err != nil {
			return nil, err
		}
		for _, f := range frames {
			msg, err := Decode(f.Raw)
			if err != nil {
				// Server-hello (first frame) is a bare JSON object we don't need.
				continue
			}
			if msg.Heartbeat != "" {
				if err := conn.WriteMessage(websocket.TextMessage, []byte(Encode(f.Raw))); err != nil {
					return nil, fmt.Errorf("tradingview: heartbeat echo: %w", err)
				}
				continue
			}
			switch msg.Func {
			case "timescale_update":
				new, err := extractBars(msg.Params)
				if err != nil {
					return nil, err
				}
				bars = append(bars, new...)
			case "series_completed":
				seenCompleted = true
			case "critical_error", "protocol_error":
				return nil, fmt.Errorf("tradingview: server error: %s %s", msg.Func, string(msg.Params))
			}
		}
		// Defensive cap: if a remote feed keeps streaming we stop once we
		// have what the caller asked for.
		if want > 0 && len(bars) >= want {
			break
		}
	}
	// TV may return bars out of order across chunks. Sort + dedupe.
	return dedupeSortBars(bars), nil
}

// extractBars walks the timescale_update payload shape:
//
//	[ "<chart_session>", { "sds_1": { "s": [ {"i":N, "v":[ts,o,h,l,c,v]}, ... ] } } ]
func extractBars(params json.RawMessage) ([]Bar, error) {
	var arr []json.RawMessage
	if err := json.Unmarshal(params, &arr); err != nil {
		return nil, fmt.Errorf("tradingview: timescale params: %w", err)
	}
	if len(arr) < 2 {
		return nil, nil
	}
	var series map[string]struct {
		S []struct {
			I int       `json:"i"`
			V []float64 `json:"v"`
		} `json:"s"`
	}
	if err := json.Unmarshal(arr[1], &series); err != nil {
		// Some timescale_update frames carry status, not data — skip.
		return nil, nil
	}
	sds, ok := series["sds_1"]
	if !ok {
		return nil, nil
	}
	out := make([]Bar, 0, len(sds.S))
	for _, e := range sds.S {
		if len(e.V) < 5 {
			continue
		}
		var vol float64
		if len(e.V) >= 6 {
			vol = e.V[5]
		}
		out = append(out, Bar{
			Time:   time.Unix(int64(e.V[0]), 0).UTC(),
			Open:   e.V[1],
			High:   e.V[2],
			Low:    e.V[3],
			Close:  e.V[4],
			Volume: vol,
		})
	}
	return out, nil
}

func dedupeSortBars(in []Bar) []Bar {
	if len(in) == 0 {
		return in
	}
	seen := make(map[int64]Bar, len(in))
	for _, b := range in {
		seen[b.Time.Unix()] = b
	}
	out := make([]Bar, 0, len(seen))
	for _, b := range seen {
		out = append(out, b)
	}
	// O(n log n) sort by time ascending.
	sortBarsByTime(out)
	return out
}

func sortBarsByTime(b []Bar) {
	// Insertion sort — N is small (hundreds to thousands), simpler than
	// pulling in sort package conditionally.
	for i := 1; i < len(b); i++ {
		j := i
		for j > 0 && b[j-1].Time.After(b[j].Time) {
			b[j-1], b[j] = b[j], b[j-1]
			j--
		}
	}
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func generateSession(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}

func quoteFieldsAny() []any {
	fields := []string{
		"ch", "chp", "current_session", "description", "local_description",
		"language", "exchange", "fractional", "is_tradable", "lp", "lp_time",
		"minmov", "minmove2", "original_name", "pricescale", "pro_name",
		"short_name", "type", "update_mode", "volume", "currency_code",
		"rchp", "rtc",
	}
	out := make([]any, len(fields))
	for i, f := range fields {
		out[i] = f
	}
	return out
}
