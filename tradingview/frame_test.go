package tradingview

import (
	"strings"
	"testing"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	body := `{"m":"set_locale","p":["en","US"]}`
	wire := Encode(body)
	if wire != "~m~34~m~"+body {
		t.Fatalf("unexpected wire: %q", wire)
	}
	frames, err := SplitFrames(wire)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 || frames[0].Raw != body {
		t.Fatalf("split: %+v", frames)
	}
	msg, err := Decode(frames[0].Raw)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Func != "set_locale" {
		t.Fatalf("func: %s", msg.Func)
	}
}

func TestSplitFramesMultiple(t *testing.T) {
	a := Encode(`{"m":"one","p":[]}`)
	b := Encode(`{"m":"two","p":[1]}`)
	frames, err := SplitFrames(a + b)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 2 {
		t.Fatalf("want 2 frames, got %d", len(frames))
	}
	if !strings.Contains(frames[0].Raw, "one") || !strings.Contains(frames[1].Raw, "two") {
		t.Fatalf("frames: %+v", frames)
	}
}

func TestSplitFramesHeartbeat(t *testing.T) {
	wire := "~m~5~m~~h~42"
	frames, err := SplitFrames(wire)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 {
		t.Fatalf("want 1 frame, got %d", len(frames))
	}
	msg, err := Decode(frames[0].Raw)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Heartbeat != "42" {
		t.Fatalf("heartbeat: %q", msg.Heartbeat)
	}
}

func TestBuildMessage(t *testing.T) {
	body, err := BuildMessage("set_auth_token", "unauthorized_user_token")
	if err != nil {
		t.Fatal(err)
	}
	if body != `{"m":"set_auth_token","p":["unauthorized_user_token"]}` {
		t.Fatalf("body: %s", body)
	}
}
