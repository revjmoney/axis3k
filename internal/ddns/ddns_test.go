package ddns

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

const testPassword = "s3cret-Pa55"

// fakeNoIP is an address-check service and a No-IP update endpoint.
type fakeNoIP struct {
	ipSrv   *httptest.Server
	upSrv   *httptest.Server
	mu      sync.Mutex
	ip      string
	ipCode  int
	answer  string
	upCode  int
	updates atomic.Int32
	lastReq *http.Request
	lastQ   map[string]string
}

func newFakeNoIP(t *testing.T) *fakeNoIP {
	t.Helper()
	f := &fakeNoIP{ip: "203.0.113.7", ipCode: 200, upCode: 200}
	f.ipSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		ip, code := f.ip, f.ipCode
		f.mu.Unlock()
		w.WriteHeader(code)
		_, _ = w.Write([]byte(" " + ip + "\n"))
	}))
	f.upSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.updates.Add(1)
		f.mu.Lock()
		f.lastReq = r
		f.lastQ = map[string]string{"hostname": r.URL.Query().Get("hostname"), "myip": r.URL.Query().Get("myip")}
		answer, code := f.answer, f.upCode
		f.mu.Unlock()
		if answer == "" {
			answer = "good " + r.URL.Query().Get("myip")
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(func() {
		f.ipSrv.Close()
		f.upSrv.Close()
	})
	return f
}

func (f *fakeNoIP) set(fn func(f *fakeNoIP)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *fakeNoIP) query() map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastQ
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Add(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func testConfig(f *fakeNoIP) config.DDNSConfig {
	return config.DDNSConfig{
		Enabled:         true,
		Provider:        "noip",
		Hostnames:       []string{"axis3k.hopto.org", "axisunderground.hopto.org"},
		Username:        "jason@example.com",
		Password:        testPassword,
		IntervalMinutes: 15,
		IPCheckURL:      f.ipSrv.URL,
		Contact:         "sysop@example.com",
	}
}

func newTestService(t *testing.T, f *fakeNoIP, cfg config.DDNSConfig) (*Service, *fakeClock, *bytes.Buffer) {
	t.Helper()
	clock := &fakeClock{now: time.Date(2026, 12, 20, 4, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	var logMu sync.Mutex
	h := slog.NewTextHandler(&lockedWriter{w: &logs, mu: &logMu}, &slog.HandlerOptions{Level: slog.LevelDebug})
	s := New(cfg, Options{
		HTTPClient:     f.ipSrv.Client(),
		UpdateURL:      f.upSrv.URL + "/nic/update",
		FallbackIPURLs: []string{},
		Now:            clock.Now,
		Logger:         slog.New(h),
	})
	t.Cleanup(func() {
		logMu.Lock()
		defer logMu.Unlock()
		if strings.Contains(logs.String(), testPassword) {
			t.Errorf("password leaked into the log: %s", logs.String())
		}
	})
	return s, clock, &logs
}

type lockedWriter struct {
	w  *bytes.Buffer
	mu *sync.Mutex
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func TestCheckUpdatesOnlyOnChange(t *testing.T) {
	f := newFakeNoIP(t)
	s, _, _ := newTestService(t, f, testConfig(f))
	ctx := context.Background()

	if err := s.Check(ctx); err != nil {
		t.Fatalf("first check: %v", err)
	}
	if n := f.updates.Load(); n != 1 {
		t.Fatalf("updates = %d, want 1", n)
	}
	q := f.query()
	if q["hostname"] != "axis3k.hopto.org,axisunderground.hopto.org" || q["myip"] != "203.0.113.7" {
		t.Errorf("query = %v", q)
	}
	f.mu.Lock()
	user, pass, ok := f.lastReq.BasicAuth()
	ua := f.lastReq.UserAgent()
	path := f.lastReq.URL.Path
	f.mu.Unlock()
	if !ok || user != "jason@example.com" || pass != testPassword {
		t.Errorf("basic auth = %q %q %v", user, pass, ok)
	}
	if !strings.HasPrefix(ua, "AXiS-3K-BBS/") || !strings.HasSuffix(ua, " sysop@example.com") {
		t.Errorf("user agent = %q", ua)
	}
	if path != "/nic/update" {
		t.Errorf("path = %q", path)
	}
	st := s.Status()
	if st.LastIP != "203.0.113.7" || st.CurrentIP != "203.0.113.7" || st.LastResult != "good 203.0.113.7" || st.LastError != "" || st.LastUpdate.IsZero() || st.LastCheck.IsZero() {
		t.Errorf("status = %+v", st)
	}
	if !st.Enabled || !st.Configured || st.Provider != "noip" || len(st.Hostnames) != 2 || st.Interval != 15*time.Minute {
		t.Errorf("status config = %+v", st)
	}

	// Same address, same hostnames: no update.
	if err := s.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.updates.Load(); n != 1 {
		t.Fatalf("unchanged check sent an update (%d)", n)
	}

	// New address.
	f.set(func(f *fakeNoIP) { f.ip = "198.51.100.9" })
	if err := s.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.updates.Load(); n != 2 || f.query()["myip"] != "198.51.100.9" {
		t.Fatalf("address change: updates %d query %v", n, f.query())
	}

	// New hostname list.
	cfg := testConfig(f)
	cfg.Hostnames = []string{"axis3k.hopto.org"}
	s.Reload(cfg)
	if err := s.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.updates.Load(); n != 3 || f.query()["hostname"] != "axis3k.hopto.org" {
		t.Fatalf("hostname change: updates %d query %v", n, f.query())
	}

	// A forced update always goes out.
	f.set(func(f *fakeNoIP) { f.answer = "nochg 198.51.100.9" })
	if err := s.UpdateNow(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.updates.Load(); n != 4 {
		t.Fatalf("forced update: updates %d", n)
	}
	if st := s.Status(); st.LastResult != "nochg 198.51.100.9" || st.LastIP != "198.51.100.9" {
		t.Errorf("after nochg: %+v", st)
	}
}

func TestDisabledAndUnconfigured(t *testing.T) {
	f := newFakeNoIP(t)
	cfg := testConfig(f)
	cfg.Enabled = false
	s, _, _ := newTestService(t, f, cfg)
	if err := s.Check(context.Background()); !errors.Is(err, ErrDisabled) {
		t.Errorf("disabled check: %v", err)
	}
	if err := s.UpdateNow(context.Background()); !errors.Is(err, ErrDisabled) {
		t.Errorf("disabled update: %v", err)
	}
	cfg.Enabled = true
	cfg.Password = ""
	s.Reload(cfg)
	if err := s.UpdateNow(context.Background()); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("unconfigured: %v", err)
	}
	if st := s.Status(); st.LastError == "" || st.Configured {
		t.Errorf("unconfigured status: %+v", st)
	}
	cfg.Password = testPassword
	cfg.Provider = "dyndns"
	s.Reload(cfg)
	if err := s.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Errorf("provider: %v", err)
	}
	if n := f.updates.Load(); n != 0 {
		t.Errorf("updates = %d", n)
	}
}

func TestFatalAnswersPause(t *testing.T) {
	for _, code := range []string{"badauth", "badagent", "abuse", "nohost", "!donator"} {
		t.Run(code, func(t *testing.T) {
			f := newFakeNoIP(t)
			f.set(func(f *fakeNoIP) { f.answer = code })
			s, _, _ := newTestService(t, f, testConfig(f))
			ctx := context.Background()
			err := s.Check(ctx)
			if err == nil || !strings.HasPrefix(err.Error(), code) {
				t.Fatalf("check: %v", err)
			}
			if strings.Contains(err.Error(), testPassword) {
				t.Fatal("password in error")
			}
			if st := s.Status(); !st.Paused || st.LastResult != code {
				t.Fatalf("status = %+v", st)
			}
			if err := s.Check(ctx); !errors.Is(err, ErrPaused) {
				t.Fatalf("paused check: %v", err)
			}
			if n := f.updates.Load(); n != 1 {
				t.Fatalf("paused service sent %d updates", n)
			}
			// Reloading identical settings keeps the pause.
			s.Reload(testConfig(f))
			if err := s.Check(ctx); !errors.Is(err, ErrPaused) {
				t.Fatalf("same settings: %v", err)
			}
			// New credentials clear it.
			f.set(func(f *fakeNoIP) { f.answer = "" })
			cfg := testConfig(f)
			cfg.Password = "another-" + testPassword
			s.Reload(cfg)
			if s.Status().Paused {
				t.Fatal("reload kept the pause")
			}
			if err := s.Check(ctx); err != nil {
				t.Fatalf("after new settings: %v", err)
			}
			if n := f.updates.Load(); n != 2 {
				t.Fatalf("updates = %d", n)
			}
		})
	}
}

func TestForcedUpdateClearsPause(t *testing.T) {
	f := newFakeNoIP(t)
	f.set(func(f *fakeNoIP) { f.answer = "badauth" })
	s, _, _ := newTestService(t, f, testConfig(f))
	_ = s.Check(context.Background())
	f.set(func(f *fakeNoIP) { f.answer = "" })
	if err := s.UpdateNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); st.Paused || st.LastError != "" {
		t.Errorf("status = %+v", st)
	}
}

func TestServerErrorBacksOff(t *testing.T) {
	f := newFakeNoIP(t)
	f.set(func(f *fakeNoIP) { f.answer = "911" })
	s, clock, _ := newTestService(t, f, testConfig(f))
	ctx := context.Background()
	if err := s.Check(ctx); err == nil || !strings.HasPrefix(err.Error(), "911") {
		t.Fatalf("911: %v", err)
	}
	if st := s.Status(); st.Paused || st.RetryAfter.IsZero() {
		t.Fatalf("status = %+v", st)
	}
	clock.Add(10 * time.Minute)
	if err := s.Check(ctx); !errors.Is(err, ErrBackoff) {
		t.Fatalf("backoff: %v", err)
	}
	clock.Add(21 * time.Minute)
	f.set(func(f *fakeNoIP) { f.answer = "" })
	if err := s.Check(ctx); err != nil {
		t.Fatalf("after backoff: %v", err)
	}
	if n := f.updates.Load(); n != 2 {
		t.Fatalf("updates = %d", n)
	}
	if !s.Status().RetryAfter.IsZero() {
		t.Error("retryAfter kept after success")
	}
}

func TestOtherFailuresRetry(t *testing.T) {
	f := newFakeNoIP(t)
	f.set(func(f *fakeNoIP) { f.answer = "weird stuff" })
	s, _, _ := newTestService(t, f, testConfig(f))
	ctx := context.Background()
	if err := s.Check(ctx); err == nil || !strings.Contains(err.Error(), "unexpected") {
		t.Fatalf("unknown answer: %v", err)
	}
	if s.Status().Paused {
		t.Fatal("unknown answer paused")
	}
	f.set(func(f *fakeNoIP) { f.answer = ""; f.upCode = 500 })
	// An HTTP error with a body is parsed like any answer ("good ..."
	// would be odd but is what the body says); an empty one is an error.
	f.upSrv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.updates.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	})
	if err := s.Check(ctx); err == nil || !strings.Contains(err.Error(), "HTTP 502") {
		t.Fatalf("http error: %v", err)
	}
	f.upSrv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.updates.Add(1)
	})
	if err := s.Check(ctx); err == nil || !strings.Contains(err.Error(), "empty answer") {
		t.Fatalf("empty answer: %v", err)
	}
	if n := f.updates.Load(); n != 3 {
		t.Fatalf("updates = %d", n)
	}
}

func TestUpdateTransportErrors(t *testing.T) {
	f := newFakeNoIP(t)
	s, _, _ := newTestService(t, f, testConfig(f))
	s.updateURL = "http://127.0.0.1:1/nic/update"
	err := s.Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "request to No-IP failed") || strings.Contains(err.Error(), testPassword) {
		t.Fatalf("transport: %v", err)
	}
	s.updateURL = "://bad"
	if err := s.UpdateNow(context.Background()); err == nil || !strings.Contains(err.Error(), "building") {
		t.Fatalf("bad url: %v", err)
	}
	if s.Status().LastError == "" {
		t.Error("no LastError")
	}
}

func TestUpdateURLWithQuery(t *testing.T) {
	f := newFakeNoIP(t)
	s, _, _ := newTestService(t, f, testConfig(f))
	s.updateURL = f.upSrv.URL + "/nic/update?x=1"
	if err := s.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.query()["myip"] != "203.0.113.7" {
		t.Errorf("query = %v", f.query())
	}
}

func TestPublicIPLookup(t *testing.T) {
	f := newFakeNoIP(t)
	ctx := context.Background()

	// A bad primary falls back.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer bad.Close()
	cfg := testConfig(f)
	cfg.IPCheckURL = bad.URL
	s, _, _ := newTestService(t, f, cfg)
	s.fallbacks = []string{bad.URL, f.ipSrv.URL}
	if err := s.Check(ctx); err != nil {
		t.Fatalf("fallback: %v", err)
	}
	if s.Status().CurrentIP != "203.0.113.7" {
		t.Errorf("status = %+v", s.Status())
	}

	// Answers that are not IPv4 addresses.
	for _, answer := range []string{"2001:db8::1", "hello", "::ffff:1.2.3.4", strings.Repeat("x", 100)} {
		f.set(func(f *fakeNoIP) { f.ip = answer })
		s2, _, _ := newTestService(t, f, testConfig(f))
		err := s2.Check(ctx)
		if err == nil || !strings.Contains(err.Error(), "not an IPv4 address") {
			t.Errorf("%q: %v", answer, err)
		}
		if st := s2.Status(); st.LastError == "" || st.LastCheck.IsZero() {
			t.Errorf("%q status: %+v", answer, st)
		}
	}
	f.set(func(f *fakeNoIP) { f.ip = "203.0.113.7"; f.ipCode = 503 })
	s3, _, _ := newTestService(t, f, testConfig(f))
	if err := s3.Check(ctx); err == nil || !strings.Contains(err.Error(), "HTTP 503") {
		t.Errorf("503: %v", err)
	}
	// Unreachable and malformed URLs.
	cfg = testConfig(f)
	cfg.IPCheckURL = "http://127.0.0.1:1/"
	s4, _, _ := newTestService(t, f, cfg)
	s4.fallbacks = []string{"://bad"}
	if err := s4.Check(ctx); err == nil || !strings.Contains(err.Error(), "public IP lookup failed") {
		t.Errorf("unreachable: %v", err)
	}
	s4.fallbacks = nil
	s4.cfg.IPCheckURL = ""
	if _, err := s4.publicIP(ctx, ""); err == nil || !strings.Contains(err.Error(), "no address check URL") {
		t.Errorf("no urls: %v", err)
	}
	if n := f.updates.Load(); n != 1 {
		t.Errorf("updates = %d", n)
	}
}

func TestStartStopLoop(t *testing.T) {
	f := newFakeNoIP(t)
	cfg := testConfig(f)
	cfg.Enabled = false
	s, _, _ := newTestService(t, f, cfg)
	s.Stop() // not started: no-op
	s.Start(context.Background())
	s.Start(context.Background()) // already running
	if !s.Status().Running {
		t.Fatal("not running")
	}
	cfg.Enabled = true
	s.Reload(cfg) // wakes the loop, which updates straight away
	deadline := time.Now().Add(5 * time.Second)
	for f.updates.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if f.updates.Load() == 0 {
		t.Fatal("loop never updated after enabling")
	}
	s.Stop()
	if s.Status().Running {
		t.Error("still running after Stop")
	}

	// A failing check is logged, not fatal.
	f.set(func(f *fakeNoIP) { f.answer = "weird" })
	cfg.Hostnames = []string{"other.hopto.org"}
	s2, _, logs := newTestService(t, f, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	s2.Start(ctx)
	deadline = time.Now().Add(5 * time.Second)
	for s2.Status().LastError == "" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	s2.Stop()
	if s2.Status().LastError == "" {
		t.Fatal("loop did not record the failure")
	}
	_ = logs
}

func TestDefaults(t *testing.T) {
	s := New(config.DDNSConfig{}, Options{})
	if s.updateURL != DefaultUpdateURL || len(s.fallbacks) != len(DefaultFallbackIPURLs) || s.client == nil || s.now == nil || s.log == nil {
		t.Errorf("defaults: %+v", s)
	}
	if ua := s.userAgent(s.Config()); !strings.HasSuffix(ua, " "+DefaultContact) {
		t.Errorf("default user agent %q", ua)
	}
	if st := s.Status(); st.Provider != "noip" || st.Interval != 15*time.Minute || st.Enabled {
		t.Errorf("default status: %+v", st)
	}
}

func TestIsIPv4(t *testing.T) {
	for s, want := range map[string]bool{"1.2.3.4": true, "255.255.255.255": true, "::1": false, "::ffff:1.2.3.4": false, "1.2.3": false, "": false} {
		if got := IsIPv4(s); got != want {
			t.Errorf("IsIPv4(%q) = %v", s, got)
		}
	}
	if hostOf("::") != "::" || hostOf("https://a.example/x") != "a.example" {
		t.Error("hostOf")
	}
}
