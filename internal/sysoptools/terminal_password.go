package sysoptools

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// DefaultTerminalPassword is the SysOp terminal password a board has until
// the sysop changes it: the in-BBS SysOp menu asks for it before it opens a
// board editor.
const DefaultTerminalPassword = "coolsysop"

// defaultTerminalPasswordHash is the bcrypt hash of DefaultTerminalPassword.
// An empty sysopTerminalPasswordHash in config.json checks against it, so a
// board that never set a password works out of the box.
const defaultTerminalPasswordHash = "$2a$10$9iI6Jyv1iC5KEWlQpzmEme3XXwwHwGGU89ypknycpqfO45Ne/UbqK"

// MinTerminalPasswordLen is the shortest SysOp terminal password accepted.
const MinTerminalPasswordLen = 4

// ErrTerminalPasswordShort refuses a new terminal password that is too short.
var ErrTerminalPasswordShort = fmt.Errorf("the password must be at least %d characters", MinTerminalPasswordLen)

// CheckTerminalPasswordHash reports whether pw matches hash, the stored
// sysopTerminalPasswordHash; an empty hash means the default password.
func CheckTerminalPasswordHash(hash, pw string) bool {
	if pw == "" {
		return false
	}
	if hash == "" {
		hash = defaultTerminalPasswordHash
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// TerminalPasswordIsDefault reports whether hash leaves the default password
// in force.
func TerminalPasswordIsDefault(hash string) bool {
	return hash == "" || CheckTerminalPasswordHash(hash, DefaultTerminalPassword)
}

// CheckTerminalPassword checks pw against the SysOp terminal password in
// configDir's config.json as it is on disk now, so a password changed on
// another node or with the helper takes effect at once.
func CheckTerminalPassword(configDir, pw string) (bool, error) {
	c, err := config.LoadServerConfig(configDir)
	if err != nil {
		return false, err
	}
	return CheckTerminalPasswordHash(c.SysopTerminalPasswordHash, pw), nil
}

// SetTerminalPassword stores the bcrypt hash of pw as the SysOp terminal
// password in configDir's config.json, under the file's lock.
func SetTerminalPassword(configDir, pw string) error {
	if len(pw) < MinTerminalPasswordLen {
		return ErrTerminalPasswordShort
	}
	h, err := HashPassword(pw)
	if err != nil {
		return err
	}
	_, err = config.UpdateServerConfig(configDir, func(c *config.ServerConfig) error {
		c.SysopTerminalPasswordHash = h
		return nil
	})
	return err
}

// ResetTerminalPassword puts the default password back (it removes the
// stored hash).
func ResetTerminalPassword(configDir string) error {
	_, err := config.UpdateServerConfig(configDir, func(c *config.ServerConfig) error {
		if c.SysopTerminalPasswordHash == "" {
			return config.ErrNoChange
		}
		c.SysopTerminalPasswordHash = ""
		return nil
	})
	if errors.Is(err, config.ErrNoChange) {
		return nil
	}
	return err
}

// Terminal gate limits: this many wrong passwords in a row lock the key
// (a node) out for TerminalLockout.
const (
	TerminalMaxTries = 3
	TerminalLockout  = time.Minute
)

// TerminalGate counts wrong SysOp terminal passwords per key (the BBS uses
// the node) and locks a key out for TerminalLockout after TerminalMaxTries
// wrong ones in a row. It is safe for concurrent use.
type TerminalGate struct {
	mu      sync.Mutex
	fails   map[string]int
	until   map[string]time.Time
	nowFn   func() time.Time
	tries   int
	lockFor time.Duration
}

// NewTerminalGate returns a gate with the standard limits.
func NewTerminalGate() *TerminalGate {
	return &TerminalGate{fails: map[string]int{}, until: map[string]time.Time{}, nowFn: time.Now, tries: TerminalMaxTries, lockFor: TerminalLockout}
}

// SetClock replaces the gate's clock (tests).
func (g *TerminalGate) SetClock(now func() time.Time) {
	g.mu.Lock()
	g.nowFn = now
	g.mu.Unlock()
}

// Locked reports whether key is locked out, and for how much longer.
func (g *TerminalGate) Locked(key string) (bool, time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.lockedLocked(key)
}

func (g *TerminalGate) lockedLocked(key string) (bool, time.Duration) {
	u, ok := g.until[key]
	if !ok {
		return false, 0
	}
	left := u.Sub(g.nowFn())
	if left <= 0 {
		delete(g.until, key)
		delete(g.fails, key)
		return false, 0
	}
	return true, left
}

// TriesLeft is how many wrong passwords key may still give before it is
// locked out.
func (g *TerminalGate) TriesLeft(key string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	if locked, _ := g.lockedLocked(key); locked {
		return 0
	}
	return g.tries - g.fails[key]
}

// Record notes the outcome of one password try for key. A right password
// clears the count. A wrong one counts; the one that reaches the limit locks
// the key out, and lockedNow reports it.
func (g *TerminalGate) Record(key string, ok bool) (lockedNow bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if ok {
		delete(g.fails, key)
		delete(g.until, key)
		return false
	}
	g.fails[key]++
	if g.fails[key] >= g.tries {
		g.until[key] = g.nowFn().Add(g.lockFor)
		g.fails[key] = 0
		return true
	}
	return false
}
