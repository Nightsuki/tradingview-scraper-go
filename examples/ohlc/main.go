// Example: pull 250 daily OHLC candles for a US stock.
//
//	go run github.com/Nightsuki/tradingview-scraper-go/examples/ohlc NASDAQ:NVDA
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/Nightsuki/tradingview-scraper-go/tradingview"
)

func main() {
	sym := "NASDAQ:NVDA"
	if len(os.Args) > 1 {
		sym = os.Args[1]
	}
	c := tradingview.NewClient()
	c.Cookies = os.Getenv("TV_COOKIE") // optional

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	bars, err := c.History(ctx, tradingview.StreamConfig{
		ExchangeSymbol: sym,
		Resolution:     tradingview.Res1D,
		Bars:           250,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("got %d daily bars for %s\n", len(bars), sym)
	if len(bars) > 0 {
		first, last := bars[0], bars[len(bars)-1]
		fmt.Printf("first: %s close=%.2f vol=%.0f\n", first.Time.Format("2006-01-02"), first.Close, first.Volume)
		fmt.Printf("last:  %s close=%.2f vol=%.0f\n", last.Time.Format("2006-01-02"), last.Close, last.Volume)
	}
}
