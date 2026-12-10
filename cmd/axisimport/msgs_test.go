package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseAxisMsgs(t *testing.T) {
	in := "\x01MSG\nnum=1\nfrom=Rev\nto=All\nsubj=hello\ndate=2026-11-12 16:11\nnet=Pabc\n\nline one\n\nline three\n" +
		"\x01MSG\nnum=2\nfrom=cnc4life\nto=RevJMoney\nsubj=re\ndate=2026-11-13 09:05\n\nok\n"
	loc := time.FixedZone("EST", -5*3600)
	got, err := parseAxisMsgs(strings.NewReader(in), loc)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d posts, want 2", len(got))
	}
	p := got[0]
	if p.From != "Rev" || p.To != "All" || p.Subject != "hello" || p.Body != "line one\n\nline three" {
		t.Errorf("post 1 = %+v", p)
	}
	if want := time.Date(2026, 11, 12, 16, 11, 0, 0, loc); !p.Date.Equal(want) {
		t.Errorf("post 1 date %v, want %v", p.Date, want)
	}
	if got[1].From != "cnc4life" || got[1].Body != "ok" {
		t.Errorf("post 2 = %+v", got[1])
	}
}
