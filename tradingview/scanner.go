package tradingview

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const (
	scannerBase = "https://scanner.tradingview.com"
)

// SymbolOverview is the response shape of the validate endpoint.
//
//	GET /symbol?symbol=EXCHANGE:TICKER&fields=...
type SymbolOverview struct {
	Symbol      string                 `json:"-"`
	Description string                 `json:"description"`
	Type        string                 `json:"type"`
	Market      string                 `json:"market"`
	Close       float64                `json:"close"`
	Volume      float64                `json:"volume"`
	UpdateMode  string                 `json:"update_mode"`
	Raw         map[string]any         `json:"-"`
	extra       map[string]json.Number `json:"-"`
}

// Overview fetches the per-symbol metadata used to validate a ticker and
// pull a small set of fields. The default field set is good for IV /
// option-flow validation; pass extraFields to request more.
func (c *Client) Overview(ctx context.Context, exchangeSymbol string, extraFields ...string) (*SymbolOverview, error) {
	exch, sym, err := splitExchangeSymbol(exchangeSymbol)
	if err != nil {
		return nil, err
	}
	fields := []string{"market", "type", "description", "close", "volume", "update_mode"}
	fields = append(fields, extraFields...)

	q := url.Values{}
	q.Set("symbol", exch+":"+sym)
	q.Set("fields", strings.Join(fields, ","))
	q.Set("no_404", "false")
	u := scannerBase + "/symbol?" + q.Encode()

	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	c.applyHeaders(req)

	hc := c.http()
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("tradingview: overview %s: %d: %s", exchangeSymbol, resp.StatusCode, trimForError(string(body)))
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("tradingview: overview decode: %w", err)
	}
	out := &SymbolOverview{Symbol: exchangeSymbol, Raw: raw}
	if err := json.Unmarshal(body, out); err != nil {
		return nil, err
	}
	return out, nil
}

// ScanRow is one row of a scanner POST response. `Values` is the column
// data in the same order as the columns you requested.
type ScanRow struct {
	Symbol string `json:"s"`
	Values []any  `json:"d"`
}

// scanResponse mirrors the JSON returned by /america/scan and friends.
type scanResponse struct {
	TotalCount int       `json:"totalCount"`
	Data       []ScanRow `json:"data"`
}

// Scan runs a scanner.tradingview.com bulk query. market is the screener
// segment (e.g. "america" for US equities). columns is the list of column
// names to pull (RSI, MACD.macd, close, volume, Volatility.D, ...).
//
// tickers should be in "EXCHANGE:SYMBOL" format. When tickers is empty,
// Scan returns the default screener result for the market — useful for
// market-wide unusual-options or volatility filters.
func (c *Client) Scan(ctx context.Context, market string, tickers []string, columns []string) ([]ScanRow, error) {
	if market == "" {
		market = "america"
	}
	payload := map[string]any{
		"symbols": map[string]any{
			"tickers": tickers,
			"query":   map[string]any{"types": []string{}},
		},
		"columns": columns,
	}
	b, _ := json.Marshal(payload)

	u := fmt.Sprintf("%s/%s/scan", scannerBase, url.PathEscape(market))
	req, _ := http.NewRequestWithContext(ctx, "POST", u, bytes.NewReader(b))
	c.applyHeaders(req)
	req.Header.Set("Content-Type", "text/plain;charset=UTF-8")

	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("tradingview: scan %s: %d: %s", market, resp.StatusCode, trimForError(string(respBody)))
	}
	var out scanResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		return nil, fmt.Errorf("tradingview: scan decode: %w", err)
	}
	return out.Data, nil
}

// Technicals is a convenience wrapper around Scan that returns the
// common recommendation + raw-indicator columns for a single ticker.
type Technicals struct {
	Symbol       string
	RSI          float64
	StochK       float64
	MACD         float64
	Close        float64
	High         float64
	Low          float64
	Volume       float64
	VolatilityD  float64 // daily realized vol (%)
	VolatilityW  float64
	VolatilityM  float64
	RecommendAll float64 // -1..+1, +1 = strong buy
}

var technicalColumns = []string{
	"RSI", "Stoch.K", "MACD.macd", "close", "high", "low", "volume",
	"Volatility.D", "Volatility.W", "Volatility.M", "Recommend.All",
}

// GetTechnicals returns the technical-indicator snapshot for a single
// ticker. This is the cheapest "what does TV think of this symbol right
// now?" probe and is ideal as a sanity check for our own IV / UOA logic.
func (c *Client) GetTechnicals(ctx context.Context, exchangeSymbol string) (*Technicals, error) {
	rows, err := c.Scan(ctx, "america", []string{exchangeSymbol}, technicalColumns)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("tradingview: no technicals row for %s", exchangeSymbol)
	}
	r := rows[0]
	if len(r.Values) < len(technicalColumns) {
		return nil, fmt.Errorf("tradingview: short technicals row: got %d cols want %d", len(r.Values), len(technicalColumns))
	}
	f := func(i int) float64 { v, _ := r.Values[i].(float64); return v }
	return &Technicals{
		Symbol:       r.Symbol,
		RSI:          f(0),
		StochK:       f(1),
		MACD:         f(2),
		Close:        f(3),
		High:         f(4),
		Low:          f(5),
		Volume:       f(6),
		VolatilityD:  f(7),
		VolatilityW:  f(8),
		VolatilityM:  f(9),
		RecommendAll: f(10),
	}, nil
}

// splitExchangeSymbol enforces the EXCHANGE:SYMBOL invariant.
func splitExchangeSymbol(s string) (string, string, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("tradingview: bad symbol %q, want EXCHANGE:SYMBOL (e.g. NASDAQ:NVDA)", s)
	}
	return parts[0], parts[1], nil
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}
