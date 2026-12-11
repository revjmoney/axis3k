package shopcalc

import (
	"math"
	"testing"
)

func near(t *testing.T, what string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %.4f, want %.4f", what, got, want)
	}
}

// Values checked against the Machinery's Handbook formulas and the usual
// shop charts.
func TestSpeedsAndFeeds(t *testing.T) {
	near(t, "RPM 1/2in at 300 SFM", RPM(300, 0.5), 2291.83, 0.01) // chart: ~2292
	near(t, "RPM 1/4in at 800 SFM", RPM(800, 0.25), 12223.1, 0.1)
	near(t, "SFM back", SFM(RPM(300, 0.5), 0.5), 300, 1e-9)
	near(t, "RPM 10mm at 100 m/min", RPMMetric(100, 10), 3183.1, 0.1)
	near(t, "Feed 10000rpm 2fl 0.002", Feed(10000, 2, 0.002), 40, 1e-9)
	near(t, "Chip load back", ChipLoad(40, 10000, 2), 0.002, 1e-12)
	if RPM(300, 0) != 0 || ChipLoad(10, 0, 2) != 0 {
		t.Error("a zero diameter or rpm must not divide by zero")
	}
}

func TestTapDrillsMatchTheChart(t *testing.T) {
	// The formula lands within 0.003in of the chart drill for coarse inch taps.
	for _, c := range []struct {
		size       string
		major, tpi float64
	}{
		{"1/4-20", 0.25, 20}, {"5/16-18", 0.3125, 18}, {"3/8-16", 0.375, 16},
		{"1/2-13", 0.5, 13}, {"10-24", 0.19, 24}, {"10-32", 0.19, 32},
	} {
		tap, ok := FindTap(c.size)
		if !ok {
			t.Fatalf("%s missing from CommonTaps", c.size)
		}
		near(t, c.size+" drill", TapDrillInch(c.major, c.tpi), tap.DrillIn, 0.004)
	}
	for _, c := range []struct {
		size         string
		major, pitch float64
	}{{"M6x1.0", 6, 1}, {"M8x1.25", 8, 1.25}, {"M10x1.5", 10, 1.5}, {"M4x0.7", 4, 0.7}} {
		tap, _ := FindTap(c.size)
		near(t, c.size+" drill", TapDrillMetric(c.major, c.pitch)/MMPerInch, tap.DrillIn, 0.002)
	}
	if _, ok := FindTap(" m6X1.0 "); !ok {
		t.Error("lookup should ignore case and spaces")
	}
}

func TestBoltCircle(t *testing.T) {
	p := BoltCircle(4, 2, 0, 0, 0)
	want := []Point{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}
	for i := range want {
		if p[i] != want[i] {
			t.Errorf("hole %d = %+v, want %+v", i+1, p[i], want[i])
		}
	}
	p = BoltCircle(6, 3, 1, 1, 30)
	near(t, "6 holes x", p[0].X, 1+1.5*math.Cos(math.Pi/6), 1e-9)
	near(t, "6 holes y", p[0].Y, 1.75, 1e-9)
}

func TestLookupAndFractions(t *testing.T) {
	for _, in := range []string{"g1", "G01", " G001 "} {
		if c, ok := LookupCode(in); !ok || c.Code != "G1" {
			t.Errorf("LookupCode(%q) = %v %v", in, c, ok)
		}
	}
	if c, ok := LookupCode("m30"); !ok || c.Meaning != "Program end and rewind" {
		t.Errorf("M30 = %v", c)
	}
	if c, ok := LookupCode("G0"); !ok || c.Code != "G0" {
		t.Errorf("G0 = %v", c)
	}
	if _, ok := LookupCode("X1"); ok {
		t.Error("X1 is not a code")
	}
	for in, want := range map[float64]string{0.3125: "5/16", 0.5: "1/2", 1.25: "1-1/4", 0.201: "", 2: "2", 0.4219: "27/64"} {
		if got := Fraction(in); got != want {
			t.Errorf("Fraction(%v) = %q, want %q", in, got, want)
		}
	}
}
