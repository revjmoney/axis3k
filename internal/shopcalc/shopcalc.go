// Package shopcalc holds the machinist's formulas behind the board's Shop
// Calculator (RUN:SHOPCALC): spindle speed and surface speed, feed and chip
// load, tap drills, bolt circles, unit conversion, and a G-code and M-code
// list. It is AXiS/3K only. Every result is a starting point; the screens say
// so, and a tool maker's own data wins.
package shopcalc

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// MMPerInch is the exact inch.
const MMPerInch = 25.4

// RPM is the spindle speed for a surface speed in feet per minute and a
// tool (or, on a lathe, work) diameter in inches: 12 x SFM / (pi x D).
func RPM(sfm, diaIn float64) float64 {
	if diaIn <= 0 {
		return 0
	}
	return 12 * sfm / (math.Pi * diaIn)
}

// SFM is the surface speed in feet per minute at rpm on diaIn inches.
func SFM(rpm, diaIn float64) float64 {
	return math.Pi * diaIn * rpm / 12
}

// RPMMetric is the spindle speed for a cutting speed in metres per minute
// and a diameter in millimetres: 1000 x Vc / (pi x D).
func RPMMetric(vcMPerMin, diaMM float64) float64 {
	if diaMM <= 0 {
		return 0
	}
	return 1000 * vcMPerMin / (math.Pi * diaMM)
}

// Feed is the table feed (per minute, in the chip load's unit) for rpm,
// a number of flutes and a chip load per tooth.
func Feed(rpm float64, flutes int, chipLoad float64) float64 {
	return rpm * float64(flutes) * chipLoad
}

// ChipLoad is the chip load per tooth for a table feed at rpm with flutes.
func ChipLoad(feed, rpm float64, flutes int) float64 {
	if rpm <= 0 || flutes <= 0 {
		return 0
	}
	return feed / (rpm * float64(flutes))
}

// TapDrillInch is the drill for about 75% thread on an inch tap of major
// diameter majorIn and tpi threads per inch: D - 1/TPI.
func TapDrillInch(majorIn, tpi float64) float64 {
	if tpi <= 0 {
		return 0
	}
	return majorIn - 1/tpi
}

// TapDrillMetric is the drill in millimetres for about 75% thread on a
// metric tap: D - pitch.
func TapDrillMetric(majorMM, pitchMM float64) float64 {
	return majorMM - pitchMM
}

// Tap is one common tap and the drill shops use for it.
type Tap struct {
	Size    string
	Drill   string
	DrillIn float64 // the drill's diameter in inches (mm sizes converted)
}

// CommonTaps are the usual tap drills for the common sizes (75% thread).
var CommonTaps = []Tap{
	{"4-40", "#43", 0.0890},
	{"6-32", "#36", 0.1065},
	{"8-32", "#29", 0.1360},
	{"10-24", "#25", 0.1495},
	{"10-32", "#21", 0.1590},
	{"1/4-20", "#7", 0.2010},
	{"1/4-28", "#3", 0.2130},
	{"5/16-18", "F", 0.2570},
	{"5/16-24", "I", 0.2720},
	{"3/8-16", "5/16", 0.3125},
	{"3/8-24", "Q", 0.3320},
	{"7/16-14", "U", 0.3680},
	{"1/2-13", "27/64", 0.4219},
	{"1/2-20", "29/64", 0.4531},
	{"5/8-11", "17/32", 0.5312},
	{"3/4-10", "21/32", 0.6562},
	{"M3x0.5", "2.5 mm", 2.5 / MMPerInch},
	{"M4x0.7", "3.3 mm", 3.3 / MMPerInch},
	{"M5x0.8", "4.2 mm", 4.2 / MMPerInch},
	{"M6x1.0", "5.0 mm", 5.0 / MMPerInch},
	{"M8x1.25", "6.8 mm", 6.8 / MMPerInch},
	{"M10x1.5", "8.5 mm", 8.5 / MMPerInch},
	{"M12x1.75", "10.2 mm", 10.2 / MMPerInch},
}

// FindTap looks a tap size up in CommonTaps, ignoring case and spaces.
func FindTap(size string) (Tap, bool) {
	want := strings.ToUpper(strings.ReplaceAll(size, " ", ""))
	for _, t := range CommonTaps {
		if strings.ToUpper(t.Size) == want {
			return t, true
		}
	}
	return Tap{}, false
}

// Point is a hole position.
type Point struct{ X, Y float64 }

// BoltCircle places n holes evenly on a circle of diameter dia centred on
// (cx, cy), the first at startDeg degrees (0 = +X, counter-clockwise).
func BoltCircle(n int, dia, cx, cy, startDeg float64) []Point {
	if n <= 0 {
		return nil
	}
	r := dia / 2
	pts := make([]Point, n)
	for i := range pts {
		a := (startDeg + 360*float64(i)/float64(n)) * math.Pi / 180
		x, y := cx+r*math.Cos(a), cy+r*math.Sin(a)
		pts[i] = Point{clean(x), clean(y)}
	}
	return pts
}

// clean rounds away floating-point dust like 1e-16, so a hole on an axis
// prints as 0.0000 and not -0.0000.
func clean(v float64) float64 {
	v = math.Round(v*1e9) / 1e9
	if v == 0 {
		return 0
	}
	return v
}

// Material is a typical starting surface speed range for carbide tooling.
type Material struct {
	Name            string
	SFMLow, SFMHigh int
}

// CarbideSFM are rough starting ranges for uncoated or general-purpose
// coated carbide end mills. Tool makers' charts differ; theirs win.
var CarbideSFM = []Material{
	{"Aluminum (6061)", 600, 1000},
	{"Brass", 400, 800},
	{"Mild steel (1018)", 350, 500},
	{"Stainless (304)", 200, 350},
	{"Cast iron", 250, 400},
	{"Plastics (acrylic, HDPE)", 500, 1000},
	{"Hardwood", 600, 1000},
	{"MDF and plywood", 600, 1000},
}

// Code is one G-code or M-code and what it does on most controls.
type Code struct{ Code, Meaning string }

// GCodes and MCodes are the common Fanuc-style meanings. Hobby controls
// (GRBL, Mach3, LinuxCNC) follow most of them, but not all: check yours.
var GCodes = []Code{
	{"G0", "Rapid move"},
	{"G1", "Straight feed move"},
	{"G2", "Arc clockwise"},
	{"G3", "Arc counter-clockwise"},
	{"G4", "Dwell (pause)"},
	{"G17", "XY plane"},
	{"G18", "XZ plane"},
	{"G19", "YZ plane"},
	{"G20", "Inch units"},
	{"G21", "Millimetre units"},
	{"G28", "Return to home"},
	{"G40", "Cutter compensation off"},
	{"G41", "Cutter compensation left"},
	{"G42", "Cutter compensation right"},
	{"G43", "Tool length offset on"},
	{"G49", "Tool length offset off"},
	{"G54", "Work offset 1 (G55-G59: 2-6)"},
	{"G80", "Cancel canned cycle"},
	{"G81", "Drill cycle"},
	{"G82", "Drill with dwell"},
	{"G83", "Peck drill cycle"},
	{"G84", "Tapping cycle"},
	{"G90", "Absolute positioning"},
	{"G91", "Incremental positioning"},
	{"G94", "Feed per minute"},
	{"G95", "Feed per revolution"},
}

// MCodes lists the common M codes (see GCodes).
var MCodes = []Code{
	{"M0", "Program stop"},
	{"M1", "Optional stop"},
	{"M2", "Program end"},
	{"M3", "Spindle on clockwise"},
	{"M4", "Spindle on counter-clockwise"},
	{"M5", "Spindle stop"},
	{"M6", "Tool change"},
	{"M7", "Mist coolant on"},
	{"M8", "Flood coolant on"},
	{"M9", "Coolant off"},
	{"M30", "Program end and rewind"},
}

// LookupCode finds a G or M code (G1, g01 and G01 all match G1).
func LookupCode(code string) (Code, bool) {
	c := strings.ToUpper(strings.TrimSpace(code))
	if len(c) < 2 || (c[0] != 'G' && c[0] != 'M') {
		return Code{}, false
	}
	num := strings.TrimLeft(c[1:], "0")
	if num == "" {
		num = "0"
	}
	c = c[:1] + num
	list := GCodes
	if c[0] == 'M' {
		list = MCodes
	}
	for _, k := range list {
		if k.Code == c {
			return k, true
		}
	}
	return Code{}, false
}

// Fraction formats inches as the nearest 64th when that is within half a
// thousandth (0.3125 -> "5/16"), else "".
func Fraction(in float64) string {
	n := math.Round(in * 64)
	if n <= 0 || math.Abs(in-n/64) > 0.0005 {
		return ""
	}
	num, den := int(n), 64
	for num%2 == 0 && den > 1 {
		num, den = num/2, den/2
	}
	whole := num / den
	num %= den
	switch {
	case num == 0:
		return fmt.Sprintf("%d", whole)
	case whole == 0:
		return fmt.Sprintf("%d/%d", num, den)
	default:
		return fmt.Sprintf("%d-%d/%d", whole, num, den)
	}
}

// TapSizes returns the CommonTaps sizes, inch then metric, for a help line.
func TapSizes() []string {
	out := make([]string, 0, len(CommonTaps))
	for _, t := range CommonTaps {
		out = append(out, t.Size)
	}
	sort.SliceStable(out, func(i, j int) bool { return !strings.HasPrefix(out[i], "M") && strings.HasPrefix(out[j], "M") })
	return out
}
