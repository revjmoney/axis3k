package webstatus

import (
	"strings"
	"testing"
	"time"
)

func TestANSIToHTMLColorsAndGlyphs(t *testing.T) {
	// bright red on blue "A", then a CP437 full block in default colors,
	// a cursor-forward of 3, and a "<" that must be escaped.
	in := []byte("\x1b[0;1;31;44mA\x1b[0m\xdb\x1b[3C<\r\n\x1b[1;5;33;40mZ")
	got := string(ANSIToHTML(in))
	for _, want := range []string{
		`<span style="color:#ff5555;background:#0000aa">A</span>`,
		"█",
		"█   &lt;",
		`color:#ffff55`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b") || strings.Contains(got, "<\r") {
		t.Errorf("raw escape or unescaped text left in\n%s", got)
	}
}

func TestANSIToHTMLDropsSAUCEAndTrailingRows(t *testing.T) {
	in := append([]byte("\x1b[32mhi\r\n\r\n\r\n"), 0x1a)
	in = append(in, []byte("SAUCE00 title junk")...)
	got := string(ANSIToHTML(in))
	if strings.Contains(got, "SAUCE") || strings.Contains(got, "junk") {
		t.Errorf("SAUCE leaked:\n%s", got)
	}
	if strings.Count(got, "\n") > 1 {
		t.Errorf("blank trailing rows kept:\n%q", got)
	}
}

func TestPageShowsLogo(t *testing.T) {
	b, err := Page(snap(time.Now()), Info{TelnetPort: 2322, Logo: []byte("\x1b[1;36mAXiS")})
	if err != nil {
		t.Fatal(err)
	}
	p := string(b)
	if !strings.Contains(p, `class="logo"`) || !strings.Contains(p, "AXiS</span>") {
		t.Errorf("logo missing:\n%s", p)
	}
}
