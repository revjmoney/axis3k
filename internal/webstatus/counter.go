package webstatus

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// repeatWindow is how long one address counts as one visit, so the page's
// own 30 second refresh does not run the counter up.
const repeatWindow = 30 * time.Minute

// Counter is the web page's visitor counter. The total is kept in a file;
// caller addresses are kept in memory only, for repeatWindow, and never
// shown or written anywhere.
type Counter struct {
	path string
	mu   sync.Mutex
	n    int
	seen map[string]time.Time
}

// NewCounter loads the total from path (missing or unreadable: zero).
func NewCounter(path string) *Counter {
	c := &Counter{path: path, seen: map[string]time.Time{}}
	if b, err := os.ReadFile(path); err == nil {
		c.n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	return c
}

// Hit records a page load from addr and returns the total visitors.
func (c *Counter) Hit(addr string, now time.Time) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	for a, t := range c.seen {
		if now.Sub(t) >= repeatWindow {
			delete(c.seen, a)
		}
	}
	if _, ok := c.seen[addr]; !ok {
		c.n++
		_ = os.MkdirAll(filepath.Dir(c.path), 0o755)
		tmp := c.path + ".tmp"
		if os.WriteFile(tmp, []byte(strconv.Itoa(c.n)+"\n"), 0o644) == nil {
			_ = os.Rename(tmp, c.path) // best effort: the count still shows if the disk write fails
		}
	}
	c.seen[addr] = now
	return c.n
}

// Count returns the total without recording a visit.
func (c *Counter) Count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}
