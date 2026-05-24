# tradingview-scraper-go

Unofficial Go client for TradingView's public scanner endpoint and chart
WebSocket. A focused port of [mnwato/tradingview-scraper](https://github.com/mnwato/tradingview-scraper),
scoped to historical OHLCV + indicator snapshots — the subset most useful
for quantitative cross-checks against your own option-flow / IV pipelines.

```
go get github.com/Nightsuki/tradingview-scraper-go
```

## What it does

| Capability | API | Endpoint |
|---|---|---|
| Historical OHLCV (1m → 1mo) | `Client.History` | WS `data.tradingview.com` |
| Symbol overview (close / volume / market) | `Client.Overview` | REST `scanner.tradingview.com/symbol` |
| Technicals (RSI / MACD / Stoch / Vol.D-W-M / Recommend.All) | `Client.GetTechnicals` | REST `scanner.tradingview.com/<market>/scan` |
| Arbitrary scanner column query | `Client.Scan` | REST `scanner.tradingview.com/<market>/scan` |

What it explicitly is **not**: a full TradingView UI scraper. Ideas, news,
minds, market movers, custom-script studies — out of scope. Use the
upstream Python lib if you need those.

## Quick start

```go
package main

import (
    "context"
    "fmt"
    "github.com/Nightsuki/tradingview-scraper-go/tradingview"
)

func main() {
    c := tradingview.NewClient() // anonymous; pass c.Cookies for auth

    bars, _ := c.History(context.Background(), tradingview.StreamConfig{
        ExchangeSymbol: "NASDAQ:NVDA",
        Resolution:     tradingview.Res1D,
        Bars:           250,
    })
    fmt.Println(len(bars), "bars, last close", bars[len(bars)-1].Close)

    t, _ := c.GetTechnicals(context.Background(), "NASDAQ:NVDA")
    fmt.Printf("RSI=%.2f  Vol.D=%.2f%%\n", t.RSI, t.VolatilityD)
}
```

## Authentication

Anonymous works for all current endpoints (OHLC + scanner). To use a
logged-in session (e.g. for personalized watchlists added in a later
version), set `Client.Cookies` to your browser's `Cookie` header value:

```go
c := tradingview.NewClient()
c.Cookies = "sessionid=...; sessionid_sign=...; ..."
```

Cookies expire — refresh from a logged-in browser when you see 401s.

## Limits

- **Concurrency**: TV will close the socket if you open >5 chart sessions
  per IP. Use a worker pool with a small ceiling.
- **No batch**: one WS connection ≈ one symbol's history. For N symbols,
  open N sequential or pooled connections.
- **TOS**: this hits TV's non-public protocol. It can break when TV ships
  a protocol change. Treat as a soft data source — not a replacement for
  an SLA'd broker API.

## Why this exists

Option-flow and IV signals benefit from a cheap second opinion on price
history and indicator agreement. TV's scanner is free, well-known, and
computes the same indicators retail traders see — a useful sanity check
before surfacing a recommendation.

## License

MIT
