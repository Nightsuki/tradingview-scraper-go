// Example: pull TradingView technicals for a single ticker.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/NavOption/tradingview-scraper-go/tradingview"
)

func main() {
	sym := "NASDAQ:NVDA"
	if len(os.Args) > 1 {
		sym = os.Args[1]
	}
	c := tradingview.NewClient()
	c.Cookies = os.Getenv("TV_COOKIE")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	t, err := c.GetTechnicals(ctx, sym)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s  close=%.2f  RSI=%.2f  MACD=%.4f  VolatilityD=%.2f%%  Rec=%.2f\n",
		t.Symbol, t.Close, t.RSI, t.MACD, t.VolatilityD, t.RecommendAll)
}
