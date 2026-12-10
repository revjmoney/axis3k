package webstatus

import (
	"bytes"
	"html"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

const (
	artCols    = 80
	artMaxRows = 100
)

// DOS palette in SGR order (30..37), normal then bright.
var dosColors = [16]string{
	"#000000", "#aa0000", "#00aa00", "#aa5500", "#0000aa", "#aa00aa", "#00aaaa", "#aaaaaa",
	"#555555", "#ff5555", "#55ff55", "#ffff55", "#5555ff", "#ff55ff", "#55ffff", "#ffffff",
}

type artCell struct {
	r      rune
	fg, bg int
}

// ANSIToHTML draws a CP437 .ANS screen as HTML for a <pre>: one line per
// row, colored spans, all text escaped. It understands colors (iCE blink
// as bright backgrounds), cursor moves and line ends, which is what BBS
// logos use; anything else is skipped. A SAUCE record is ignored.
func ANSIToHTML(data []byte) []byte {
	if i := bytes.IndexByte(data, 0x1a); i >= 0 {
		data = data[:i]
	}
	var rows [][]artCell
	x, y, fg, bg := 0, 0, 7, 0
	bold, blink := false, false
	sx, sy := 0, 0
	put := func(r rune) {
		if x >= artCols {
			x, y = 0, y+1
		}
		if y >= artMaxRows {
			return
		}
		for len(rows) <= y {
			rows = append(rows, nil)
		}
		for len(rows[y]) <= x {
			rows[y] = append(rows[y], artCell{' ', 7, 0})
		}
		f, b := fg, bg
		if bold {
			f |= 8
		}
		if blink {
			b |= 8
		}
		rows[y][x] = artCell{r, f, b}
		x++
	}
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case c == 0x1b && i+1 < len(data) && data[i+1] == '[':
			j := i + 2
			for j < len(data) && (data[j] >= '0' && data[j] <= '9' || data[j] == ';' || data[j] == '?') {
				j++
			}
			if j >= len(data) {
				i = j
				break
			}
			params := strings.Split(strings.TrimPrefix(string(data[i+2:j]), "?"), ";")
			n := func(k, def int) int {
				if k < len(params) {
					if v, err := strconv.Atoi(params[k]); err == nil && v > 0 {
						return v
					}
				}
				return def
			}
			switch data[j] {
			case 'm':
				for _, p := range params {
					v, err := strconv.Atoi(p)
					if err != nil {
						v = 0
					}
					switch {
					case v == 0:
						fg, bg, bold, blink = 7, 0, false, false
					case v == 1:
						bold = true
					case v == 5:
						blink = true
					case v == 22:
						bold = false
					case v == 25:
						blink = false
					case v >= 30 && v <= 37:
						fg = v - 30
					case v == 39:
						fg = 7
					case v >= 40 && v <= 47:
						bg = v - 40
					case v == 49:
						bg = 0
					}
				}
			case 'C':
				x += n(0, 1)
				if x > artCols {
					x = artCols
				}
			case 'D':
				x = max(0, x-n(0, 1))
			case 'A':
				y = max(0, y-n(0, 1))
			case 'B':
				y = min(artMaxRows, y+n(0, 1))
			case 'H', 'f':
				y, x = min(artMaxRows, n(0, 1)-1), min(artCols-1, n(1, 1)-1)
			case 's':
				sx, sy = x, y
			case 'u':
				x, y = sx, sy
			}
			i = j
		case c == '\r':
			x = 0
		case c == '\n':
			y++
		case c == '\t':
			x = min(artCols, (x/8+1)*8)
		case c < 0x20 || c == 0x7f:
			// other control bytes draw nothing
		default:
			put(charmap.CodePage437.DecodeByte(c))
		}
	}

	// drop trailing blank cells and rows
	blank := func(cl artCell) bool { return cl.bg == 0 && (cl.r == ' ' || cl.r == 0xa0) }
	for k := range rows {
		e := len(rows[k])
		for e > 0 && blank(rows[k][e-1]) {
			e--
		}
		rows[k] = rows[k][:e]
	}
	for len(rows) > 0 && len(rows[len(rows)-1]) == 0 {
		rows = rows[:len(rows)-1]
	}

	var out bytes.Buffer
	for k, row := range rows {
		if k > 0 {
			out.WriteByte('\n')
		}
		for s := 0; s < len(row); {
			e := s
			for e < len(row) && row[e].fg == row[s].fg && row[e].bg == row[s].bg {
				e++
			}
			var txt strings.Builder
			for _, cl := range row[s:e] {
				txt.WriteRune(cl.r)
			}
			esc := html.EscapeString(txt.String())
			if row[s].fg == 7 && row[s].bg == 0 {
				out.WriteString(esc)
			} else {
				out.WriteString(`<span style="color:` + dosColors[row[s].fg])
				if row[s].bg != 0 {
					out.WriteString(`;background:` + dosColors[row[s].bg])
				}
				out.WriteString(`">` + esc + `</span>`)
			}
			s = e
		}
	}
	return out.Bytes()
}
