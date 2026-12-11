package menu

import (
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func TestShopCalcScreens(t *testing.T) {
	env := newMenuEnv(t)
	input := "1" + "300\r" + "1/2\r" + "\r" + // RPM: 2292
		"6" + "1/4-20\r" + "\r" + // chart tap: #7
		"6" + "M7x1\r" + "\r" + // metric formula: 6.00 mm
		"7" + "4\r" + "2\r" + "0\r" + "\r" + // bolt circle
		"9" + "g83\r" + "\r" + // code lookup
		"1" + "abc\r" + "\r" + // bad number: back to the menu
		"q"
	r := env.runCmd("SHOPCALC", env.caller, "", input)
	if r.err != nil {
		t.Fatalf("err = %v", r.err)
	}
	if !r.has("SHOP CALCULATOR", "2292 RPM", "drill #7 (0.2010 in", "M7x1: drill 6.00 mm",
		"Hole  1", "X   1.0000", "G83  Peck drill cycle", "Nothing worked out from that.") {
		t.Errorf("output:\n%s", r.text())
	}
}

func TestParseShopNumber(t *testing.T) {
	for in, want := range map[string]float64{"0.5": 0.5, ".5": 0.5, "1/2": 0.5, "1-1/4": 1.25, " 3 ": 3} {
		if got, err := parseShopNumber(in); err != nil || got != want {
			t.Errorf("parseShopNumber(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "x", "1/0", "a/b"} {
		if _, err := parseShopNumber(in); err == nil {
			t.Errorf("parseShopNumber(%q) should fail", in)
		}
	}
}

// A "builtin" door opens a board command from the door menu.
func TestBuiltinDoorRunsShopCalc(t *testing.T) {
	env := newMenuEnv(t)
	env.e.SetDoorRegistry(map[string]config.DoorConfig{
		"SHOPCALC": {Name: "Shop Calculator", Type: "builtin", Commands: []string{"shopcalc"}},
		"BROKEN":   {Name: "Broken", Type: "builtin", Commands: []string{"NOSUCH"}},
	})
	r := env.runCmd("DOOR:", env.caller, "SHOPCALC", "8"+"1\r"+"\r"+"q")
	if r.err != nil || !r.has("1 in = 25.400 mm") {
		t.Errorf("err=%v output:\n%s", r.err, r.text())
	}
	if r = env.runCmd("DOOR:", env.caller, "BROKEN", ""); r.err != nil {
		t.Errorf("a builtin door naming no command: err=%v", r.err)
	}
}
