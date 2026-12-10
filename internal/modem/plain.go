package modem

import (
	"io"
	"sync"
)

// sgrStripper drops SGR colour sequences (ESC [ ... m) and passes every
// other byte, cursor moves and screen clears included. A sequence split
// across Write calls is still recognised. Writes from several goroutines
// are serialised so they cannot tangle the half-seen sequence.
type sgrStripper struct {
	mu  sync.Mutex
	w   io.Writer
	seq []byte // an ESC sequence seen but not finished yet
}

// NewSGRStripper wraps w so colour codes never reach it. Slow radio
// callers get plain text: colour codes cost airtime and show as junk on
// plain terminals.
func NewSGRStripper(w io.Writer) io.Writer { return &sgrStripper{w: w} }

func (s *sgrStripper) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]byte, 0, len(p))
	for _, c := range p {
		switch {
		case len(s.seq) == 0 && c == 0x1b:
			s.seq = append(s.seq, c)
		case len(s.seq) == 1:
			if c == '[' {
				s.seq = append(s.seq, c)
			} else {
				out = append(out, s.seq...)
				out = append(out, c)
				s.seq = s.seq[:0]
			}
		case len(s.seq) >= 2:
			s.seq = append(s.seq, c)
			if c >= 0x40 && c <= 0x7e { // final byte
				if c != 'm' {
					out = append(out, s.seq...)
				}
				s.seq = s.seq[:0]
			} else if len(s.seq) > 32 { // not a real sequence: let it through
				out = append(out, s.seq...)
				s.seq = s.seq[:0]
			}
		default:
			out = append(out, c)
		}
	}
	if len(out) > 0 {
		if _, err := s.w.Write(out); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}
