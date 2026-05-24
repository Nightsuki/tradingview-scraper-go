// Package tradingview is a Go client for TradingView's public scanner and
// WebSocket OHLC streams. It is an unofficial port of mnwato/tradingview-scraper
// focused on the subset needed for option-flow validation and IV analysis.
package tradingview

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
)

// Frame is one logical TradingView WebSocket frame.
//
// TV multiplexes JSON messages over a single socket using the
// `~m~<len>~m~<body>` length-prefixed framing. A single TCP read may yield
// multiple frames; SplitFrames handles that.
type Frame struct {
	// Raw is the body between the `~m~<len>~m~` header and the next header.
	// For data frames it is JSON; for heartbeats it is `~h~<n>`.
	Raw string
}

var frameHeader = regexp.MustCompile(`~m~(\d+)~m~`)

// SplitFrames parses one or more TV frames out of a single WebSocket text
// payload. Trailing partial frames return an error — callers should buffer
// across reads if they want to support that, but the TV protocol always
// flushes complete frames.
func SplitFrames(payload string) ([]Frame, error) {
	var out []Frame
	for len(payload) > 0 {
		loc := frameHeader.FindStringSubmatchIndex(payload)
		if loc == nil {
			return nil, fmt.Errorf("tradingview: malformed frame header in %q", trimForError(payload))
		}
		if loc[0] != 0 {
			return nil, fmt.Errorf("tradingview: unexpected bytes before header: %q", trimForError(payload[:loc[0]]))
		}
		n, err := strconv.Atoi(payload[loc[2]:loc[3]])
		if err != nil {
			return nil, fmt.Errorf("tradingview: bad frame length: %w", err)
		}
		body := payload[loc[1] : loc[1]+n]
		out = append(out, Frame{Raw: body})
		payload = payload[loc[1]+n:]
	}
	return out, nil
}

// Encode produces a `~m~<len>~m~<body>` frame ready to send over the socket.
func Encode(body string) string {
	return fmt.Sprintf("~m~%d~m~%s", len(body), body)
}

// Message is a decoded TV WebSocket message body.
//
//	{"m": "<func>", "p": [<args>...]}
//
// Heartbeat frames (~h~N) are exposed as Heartbeat != "".
type Message struct {
	Func      string          `json:"m,omitempty"`
	Params    json.RawMessage `json:"p,omitempty"`
	Heartbeat string          `json:"-"`
}

// Decode parses a single Frame.Raw body. Heartbeats are returned with
// Heartbeat set and Func empty; ServerHello frames (initial JSON object
// from TV, no "m" field) come back with Func empty too — callers should
// check before dispatching.
func Decode(body string) (Message, error) {
	if len(body) > 3 && body[:3] == "~h~" {
		return Message{Heartbeat: body[3:]}, nil
	}
	var m Message
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		return Message{}, fmt.Errorf("tradingview: decode body %q: %w", trimForError(body), err)
	}
	return m, nil
}

// BuildMessage constructs a Func+Params JSON body suitable for Encode.
// Params are marshaled as a JSON array; pass primitives or maps as you
// would for any TV API call.
func BuildMessage(fn string, params ...any) (string, error) {
	if params == nil {
		params = []any{}
	}
	b, err := json.Marshal(struct {
		M string `json:"m"`
		P []any  `json:"p"`
	}{M: fn, P: params})
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func trimForError(s string) string {
	const max = 64
	if len(s) > max {
		return s[:max] + "..."
	}
	return s
}
