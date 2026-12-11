package menu

// AXiS/3K: the Shop Calculator (RUN:SHOPCALC), machinist's formulas for the
// board's CNC callers. The maths lives in internal/shopcalc; this file is
// the screen: a numbered menu, a few typed numbers per calculation, plain
// text results that read the same over a radio modem as in a browser.

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/shopcalc"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// errShopCalcBack is a blank or bad answer: back to the calculator menu.
var errShopCalcBack = errors.New("back to the calculator menu")

const shopCalcMenu = "|09 ---------------------------------------------------------------------------\r\n" +
	"|15  SHOP CALCULATOR |08 starting points only: your tool maker's numbers win\r\n" +
	"|09 ---------------------------------------------------------------------------\r\n" +
	"|07  |151|07  Spindle RPM from surface speed (SFM)     |156|07  Tap drill for a tap size\r\n" +
	"|07  |152|07  Surface speed (SFM) from RPM             |157|07  Bolt circle hole positions\r\n" +
	"|07  |153|07  Feed rate from chip load                 |158|07  Inch / millimetre\r\n" +
	"|07  |154|07  Chip load from feed rate                 |159|07  G-codes and M-codes\r\n" +
	"|07  |155|07  Metric RPM and feed (m/min, mm)          |15S|07  Carbide SFM by material\r\n" +
	"|07  |15Q|07  Quit\r\n" +
	"\r\n|07 Pick one: "

func runShopCalc(c *cmdCtx, _ string) (*user.User, string, error) {
	sc := &shopCalc{c: c}
	for {
		sc.clear()
		sc.say(shopCalcMenu)
		key, err := getSessionIH(c.s).ReadKey()
		if err != nil {
			return nil, "", err
		}
		k := strings.ToUpper(string(rune(key)))
		if k == "Q" || key == 27 || key == '\r' || key == '\n' {
			return nil, "", nil
		}
		sc.say(k + "\r\n\r\n")
		err = sc.run(k)
		switch {
		case err == nil, errors.Is(err, errShopCalcBack):
			if errors.Is(err, errShopCalcBack) {
				sc.say("\r\n|12 Nothing worked out from that. |07")
			}
			c.e.pauseEnter(c.s, c.terminal, c.outputMode, "\r\n|08 Press |15Enter|08 for the calculator menu.|07")
		case errors.Is(err, io.EOF):
			return nil, "LOGOFF", err
		default:
			return nil, "", err
		}
	}
}

type shopCalc struct{ c *cmdCtx }

func (sc *shopCalc) clear() {
	terminalio.WriteProcessedBytes(sc.c.terminal, []byte(ansi.ClearScreen()), sc.c.outputMode)
}

func (sc *shopCalc) say(s string) {
	terminalio.WriteProcessedBytes(sc.c.terminal, ansi.ReplacePipeCodes([]byte(s)), sc.c.outputMode)
}

// num asks for a positive number (or zero when zeroOK). A blank or bad
// answer is errShopCalcBack.
func (sc *shopCalc) num(prompt string, zeroOK bool) (float64, error) {
	sc.say("|07 " + prompt + ": ")
	in, err := styledInput(sc.c.terminal, sc.c.s, sc.c.outputMode, 12, "")
	sc.say("\r\n")
	if err != nil {
		if errors.Is(err, errInputAborted) {
			return 0, errShopCalcBack
		}
		return 0, err
	}
	v, err := parseShopNumber(in)
	if err != nil || v < 0 || (v == 0 && !zeroOK) {
		return 0, errShopCalcBack
	}
	return v, nil
}

// parseShopNumber reads 0.5, .5, 1/2 or 1-1/4 (inch fractions too).
func parseShopNumber(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errShopCalcBack
	}
	whole := 0.0
	if i := strings.Index(s, "-"); i > 0 && strings.Contains(s[i:], "/") {
		w, err := strconv.ParseFloat(s[:i], 64)
		if err != nil {
			return 0, err
		}
		whole, s = w, s[i+1:]
	}
	if n, d, ok := strings.Cut(s, "/"); ok {
		nf, err1 := strconv.ParseFloat(n, 64)
		df, err2 := strconv.ParseFloat(d, 64)
		if err1 != nil || err2 != nil || df == 0 {
			return 0, errShopCalcBack
		}
		return whole + nf/df, nil
	}
	return strconv.ParseFloat(s, 64)
}

func (sc *shopCalc) text(prompt string, maxLen int) (string, error) {
	sc.say("|07 " + prompt + ": ")
	in, err := styledInput(sc.c.terminal, sc.c.s, sc.c.outputMode, maxLen, "")
	sc.say("\r\n")
	if errors.Is(err, errInputAborted) || (err == nil && strings.TrimSpace(in) == "") {
		return "", errShopCalcBack
	}
	return strings.TrimSpace(in), err
}

func (sc *shopCalc) result(format string, a ...any) {
	sc.say("\r\n|10 " + fmt.Sprintf(format, a...) + "|07\r\n")
}

func (sc *shopCalc) run(k string) error {
	switch k {
	case "1":
		sfm, err := sc.num("Surface speed, SFM", false)
		if err != nil {
			return err
		}
		d, err := sc.num("Tool diameter, inches (0.5 or 1/2)", false)
		if err != nil {
			return err
		}
		sc.result("%.0f RPM", shopcalc.RPM(sfm, d))
	case "2":
		rpm, err := sc.num("Spindle RPM", false)
		if err != nil {
			return err
		}
		d, err := sc.num("Tool diameter, inches", false)
		if err != nil {
			return err
		}
		sc.result("%.0f SFM (%.0f m/min)", shopcalc.SFM(rpm, d), shopcalc.SFM(rpm, d)*0.3048)
	case "3":
		rpm, err := sc.num("Spindle RPM", false)
		if err != nil {
			return err
		}
		fl, err := sc.num("Number of flutes", false)
		if err != nil {
			return err
		}
		cl, err := sc.num("Chip load per tooth, inches (0.002)", false)
		if err != nil {
			return err
		}
		ipm := shopcalc.Feed(rpm, int(fl), cl)
		sc.result("%.1f inches per minute (%.0f mm/min)", ipm, ipm*shopcalc.MMPerInch)
	case "4":
		ipm, err := sc.num("Feed rate, inches per minute", false)
		if err != nil {
			return err
		}
		rpm, err := sc.num("Spindle RPM", false)
		if err != nil {
			return err
		}
		fl, err := sc.num("Number of flutes", false)
		if err != nil {
			return err
		}
		sc.result("%.4f inches per tooth (%.3f mm)", shopcalc.ChipLoad(ipm, rpm, int(fl)), shopcalc.ChipLoad(ipm, rpm, int(fl))*shopcalc.MMPerInch)
	case "5":
		vc, err := sc.num("Cutting speed, metres per minute", false)
		if err != nil {
			return err
		}
		d, err := sc.num("Tool diameter, mm", false)
		if err != nil {
			return err
		}
		fl, err := sc.num("Number of flutes", false)
		if err != nil {
			return err
		}
		fz, err := sc.num("Chip load per tooth, mm (0.05)", false)
		if err != nil {
			return err
		}
		rpm := shopcalc.RPMMetric(vc, d)
		sc.result("%.0f RPM, feed %.0f mm/min", rpm, shopcalc.Feed(rpm, int(fl), fz))
	case "6":
		return sc.tapDrill()
	case "7":
		return sc.boltCircle()
	case "8":
		v, err := sc.num("Value (0.25, 1/4 or 6.35)", false)
		if err != nil {
			return err
		}
		in := fmt.Sprintf("%.4f in", v/shopcalc.MMPerInch)
		sc.result("%g in = %.3f mm", v, v*shopcalc.MMPerInch)
		sc.result("%g mm = %s", v, in)
	case "9":
		return sc.codes()
	case "S":
		sc.say("|15  Material                     SFM (carbide end mill)\r\n")
		for _, m := range shopcalc.CarbideSFM {
			sc.say(fmt.Sprintf("|07  %-28s |15%4d|08 - |15%-4d|08  (%d-%d m/min)\r\n", m.Name, m.SFMLow, m.SFMHigh, int(float64(m.SFMLow)*0.3048), int(float64(m.SFMHigh)*0.3048)))
		}
		sc.say("|08  Rough starting ranges. High-speed steel runs about a third of these.\r\n")
	default:
		return nil
	}
	return nil
}

func (sc *shopCalc) tapDrill() error {
	size, err := sc.text("Tap size (1/4-20, 10-32, M6x1.0)", 12)
	if err != nil {
		return err
	}
	if t, ok := shopcalc.FindTap(size); ok {
		sc.result("%s: drill %s (%.4f in, %.2f mm), about 75%% thread", t.Size, t.Drill, t.DrillIn, t.DrillIn*shopcalc.MMPerInch)
		return nil
	}
	up := strings.ToUpper(strings.ReplaceAll(size, " ", ""))
	if strings.HasPrefix(up, "M") {
		major, pitch, ok := strings.Cut(up[1:], "X")
		ma, err1 := strconv.ParseFloat(major, 64)
		pi, err2 := strconv.ParseFloat(pitch, 64)
		if !ok || err1 != nil || err2 != nil || pi <= 0 || pi >= ma {
			return errShopCalcBack
		}
		d := shopcalc.TapDrillMetric(ma, pi)
		sc.result("%s: drill %.2f mm (%.4f in), about 75%% thread", size, d, d/shopcalc.MMPerInch)
		return nil
	}
	major, tpi, ok := strings.Cut(up, "-")
	if strings.Count(up, "-") == 2 { // 1-1/4-7
		i := strings.LastIndex(up, "-")
		major, tpi, ok = up[:i], up[i+1:], true
	}
	ma, err1 := parseShopNumber(major)
	tp, err2 := strconv.ParseFloat(tpi, 64)
	if !ok || err1 != nil || err2 != nil || tp <= 0 || ma <= 1/tp {
		sc.say("|08 Known sizes: " + strings.Join(shopcalc.TapSizes(), ", ") + "\r\n")
		return errShopCalcBack
	}
	d := shopcalc.TapDrillInch(ma, tp)
	frac := ""
	if f := shopcalc.Fraction(d); f != "" {
		frac = " = " + f
	}
	sc.result("%s: drill %.4f in%s (%.2f mm), about 75%% thread", size, d, frac, d*shopcalc.MMPerInch)
	return nil
}

func (sc *shopCalc) boltCircle() error {
	n, err := sc.num("Number of holes", false)
	if err != nil {
		return err
	}
	if n > 36 {
		return errShopCalcBack
	}
	dia, err := sc.num("Bolt circle diameter", false)
	if err != nil {
		return err
	}
	start, err := sc.num("Angle of the first hole, degrees from +X (0)", true)
	if err != nil {
		return err
	}
	sc.say("|08 (centred on X0 Y0, counter-clockwise)\r\n")
	for i, p := range shopcalc.BoltCircle(int(n), dia, 0, 0, start) {
		sc.say(fmt.Sprintf("|07  Hole %2d   |15X%9.4f   Y%9.4f|07\r\n", i+1, p.X, p.Y))
	}
	return nil
}

func (sc *shopCalc) codes() error {
	code, err := sc.text("Code to look up (G83, M6), or Enter for the list", 5)
	if err == nil {
		if k, ok := shopcalc.LookupCode(code); ok {
			sc.result("%s  %s", k.Code, k.Meaning)
			sc.say("|08 Common meaning; GRBL, Mach3 and LinuxCNC differ on some codes.\r\n")
			return nil
		}
		return errShopCalcBack
	}
	if !errors.Is(err, errShopCalcBack) {
		return err
	}
	sc.clear()
	rows := max(len(shopcalc.GCodes)-len(shopcalc.MCodes), 0) + len(shopcalc.MCodes)
	for i := 0; i < rows; i++ {
		left, right := "", ""
		if i < len(shopcalc.GCodes) {
			left = fmt.Sprintf("|15%-4s|07 %-30s", shopcalc.GCodes[i].Code, shopcalc.GCodes[i].Meaning)
		} else {
			left = strings.Repeat(" ", 35)
		}
		if i < len(shopcalc.MCodes) {
			right = fmt.Sprintf("|15%-4s|07 %s", shopcalc.MCodes[i].Code, shopcalc.MCodes[i].Meaning)
		}
		sc.say(" " + left + "  " + right + "\r\n")
	}
	sc.say("|08 Common Fanuc-style meanings; check your control's manual.\r\n")
	return nil
}
