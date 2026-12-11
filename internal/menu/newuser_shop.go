package menu

import (
	"errors"
	"strings"

	"github.com/gliderlabs/ssh"
	term "golang.org/x/term"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// shopAnswers holds a new user's answers to the shop questions asked when
// shopVouch is on.
type shopAnswers struct {
	ownsMachine bool // owns a CNC router, mill, lathe, laser or 3D printer
	rotatoCAM   bool // a RotatoCAM Pro user
	// machines is what a machine owner said they run, for the Shop
	// Directory (user.Machines); empty when skipped.
	machines string
}

// vouched reports whether the answers let the caller in at once: a machine
// owner or a RotatoCAM Pro user.
func (a shopAnswers) vouched() bool { return a.ownsMachine || a.rotatoCAM }

// summary is the answers as stored on the account (user.ShopAnswers), so
// the sysop can see why an account was validated or not.
func (a shopAnswers) summary() string {
	yn := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	return "CNC owner: " + yn(a.ownsMachine) + ", RotatoCAM Pro: " + yn(a.rotatoCAM)
}

// promptShopQuestions asks the two shop questions. Only an io.EOF (caller
// gone) or a read error comes back as an error.
func (e *MenuExecutor) promptShopQuestions(s ssh.Session, terminal *term.Terminal, outputMode ansi.OutputMode, nodeNumber, termWidth, termHeight int) (shopAnswers, error) {
	var a shopAnswers
	var err error
	terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte("\r\n")), outputMode)
	a.ownsMachine, err = e.PromptYesNo(s, terminal, "|07Do you own a |15CNC machine |08(|07router, mill, lathe, laser or 3D printer|08)|07? @", outputMode, nodeNumber, termWidth, termHeight, false)
	if err != nil {
		return a, err
	}
	terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte("\r\n")), outputMode)
	a.rotatoCAM, err = e.PromptYesNo(s, terminal, "|07Are you a |15RotatoCAM Pro |07user? @", outputMode, nodeNumber, termWidth, termHeight, false)
	if err != nil {
		return a, err
	}
	if a.ownsMachine {
		terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte("\r\n|07Which machines do you run? |08(shown to everyone in the Shop Directory; Enter skips)\r\n|07: ")), outputMode)
		m, inErr := styledInput(terminal, s, outputMode, user.ShopFieldMax, "")
		if inErr != nil && !errors.Is(inErr, errInputAborted) {
			return a, inErr
		}
		a.machines = stripControl(strings.TrimSpace(m))
	}
	if a.vouched() {
		terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte("\r\n|10Welcome to the shop. |07Your account is |15validated|07.\r\n")), outputMode)
	}
	return a, nil
}
