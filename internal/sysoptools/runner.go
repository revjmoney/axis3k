package sysoptools

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
)

// Field is one question a utility asks before it runs.
type Field struct {
	Label   string
	Key     string
	Default string
	// Choices, when set, makes the field a pick list (Up/Down).
	Choices func() ([]string, error)
	// Bool makes the field a yes/no toggle; its value is "yes" or "no".
	Bool bool
}

// Utility is a board command-line tool run from the WFC.
type Utility struct {
	Title string
	Note  string
	// Fields are asked in order.
	Fields []Field
	// DryRunFirst runs with dryRun=true first and then offers the real run.
	DryRunFirst bool
	// Args gives the program (relative to the board folder, or absolute)
	// and its arguments for the answers.
	Args func(vals map[string]string, dryRun bool) (prog string, args []string, err error)
}

type runPhase int

const (
	phaseForm runPhase = iota
	phaseConfirm
	phaseRunning
	phaseDone
)

const maxLogLines = 2000

type lineMsg struct {
	run  int
	text string
}

type doneMsg struct {
	run     int
	code    int
	err     error
	stopped bool
}

// runner is the screen for one utility: its form, then the live output.
type runner struct {
	b        *Board
	u        Utility
	phase    runPhase
	field    int
	vals     map[string]string
	input    []rune
	choices  []string
	choice   int
	dry      bool // the run in progress or just finished was a dry run
	offerFor bool // after a dry run: offering the real run
	prog     string
	args     []string
	run      int
	events   chan tea.Msg
	cancel   context.CancelFunc
	stopping bool
	log      []string
	result   string
	errText  string
	width    int
	height   int
}

// RunnerModel is the screen that asks a utility's questions, runs it and
// shows its output as it comes. Esc stops a running tool.
func (b *Board) RunnerModel(u Utility) tea.Model {
	r := runner{b: b, u: u, vals: map[string]string{}, width: 80, height: 24}
	r.startField()
	return r
}

func (r runner) Init() tea.Cmd { return nil }

// startField sets up input for the current field, or moves to confirm.
func (r *runner) startField() {
	if r.field >= len(r.u.Fields) {
		r.prepare()
		return
	}
	f := r.u.Fields[r.field]
	r.input = []rune(f.Default)
	r.choices, r.choice = nil, 0
	if f.Choices != nil {
		cs, err := f.Choices()
		if err != nil {
			r.errText = err.Error()
		}
		r.choices = cs
		for i, c := range cs {
			if c == f.Default {
				r.choice = i
			}
		}
	}
	if f.Bool && f.Default == "" {
		r.input = []rune("no")
	}
}

// prepare builds the command for the answers and asks to run it.
func (r *runner) prepare() {
	r.dry = r.u.DryRunFirst && !r.offerFor
	prog, args, err := r.u.Args(r.vals, r.dry)
	if err != nil {
		r.errText = err.Error()
		r.phase = phaseForm
		r.field = 0
		r.startField()
		return
	}
	r.prog, r.args = prog, args
	r.phase = phaseConfirm
}

func (r runner) progPath() string {
	if filepath.IsAbs(r.prog) {
		return r.prog
	}
	return r.b.Path(r.prog)
}

func (r runner) commandLine() string {
	return filepath.Base(r.prog) + " " + strings.Join(r.args, " ")
}

// start runs the command and streams its output into r.events.
func (r runner) start() (runner, tea.Cmd) {
	r.run++
	r.phase = phaseRunning
	r.log = nil
	r.result, r.errText, r.stopping = "", "", false
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	cmd := exec.CommandContext(ctx, r.progPath(), r.args...)
	cmd.Dir = r.b.Root
	cmd.WaitDelay = 2 * time.Second
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	ch := make(chan tea.Msg, 64)
	r.events = ch
	run := r.run
	if err := cmd.Start(); err != nil {
		cancel()
		go func() { ch <- doneMsg{run: run, code: -1, err: err}; close(ch) }()
		return r, waitRun(ch)
	}
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		lines := make(chan struct{})
		go func() {
			for sc.Scan() {
				ch <- lineMsg{run: run, text: sc.Text()}
			}
			_, _ = io.Copy(io.Discard, pr)
			close(lines)
		}()
		err := cmd.Wait()
		_ = pw.Close()
		<-lines
		code := 0
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
			err = nil
		}
		ch <- doneMsg{run: run, code: code, err: err, stopped: ctx.Err() != nil}
		close(ch)
	}()
	return r, waitRun(ch)
}

func waitRun(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

func (r runner) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		r.width, r.height = v.Width, v.Height
		return r, nil
	case lineMsg:
		if v.run != r.run {
			return r, nil
		}
		r.log = append(r.log, cleanLine(v.text))
		if len(r.log) > maxLogLines {
			r.log = r.log[len(r.log)-maxLogLines:]
		}
		return r, waitRun(r.events)
	case doneMsg:
		if v.run != r.run {
			return r, nil
		}
		r.phase = phaseDone
		if r.cancel != nil {
			r.cancel()
		}
		switch {
		case v.err != nil:
			r.result = "Could not run: " + v.err.Error()
		default:
			r.result = fmt.Sprintf("Finished (exit %d)", v.code)
		}
		if v.stopped {
			r.result = "Stopped. Finished (exit " + fmt.Sprint(v.code) + ")"
		}
		r.offerFor = r.dry && !v.stopped && v.err == nil && v.code == 0
		return r, nil
	case tea.KeyMsg:
		return r.key(v)
	}
	return r, nil
}

func (r runner) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch r.phase {
	case phaseForm:
		return r.formKey(k)
	case phaseConfirm:
		switch {
		case k.Type == tea.KeyRunes && strings.EqualFold(string(k.Runes), "y"):
			return r.start()
		case k.Type == tea.KeyEsc || (k.Type == tea.KeyRunes && strings.EqualFold(string(k.Runes), "n")):
			r.phase, r.field = phaseForm, 0
			r.offerFor = false
			r.startField()
		}
		return r, nil
	case phaseRunning:
		if k.Type == tea.KeyEsc || k.Type == tea.KeyCtrlC {
			if r.cancel != nil && !r.stopping {
				r.stopping = true
				r.cancel()
			}
		}
		return r, nil
	case phaseDone:
		if r.offerFor && k.Type == tea.KeyRunes && strings.EqualFold(string(k.Runes), "y") {
			r.prepare()
			if r.phase == phaseConfirm {
				r.offerFor = false
				return r.start()
			}
			return r, nil
		}
		if k.Type == tea.KeyEsc || k.Type == tea.KeyEnter || k.Type == tea.KeyCtrlC ||
			(k.Type == tea.KeyRunes && strings.ContainsAny(strings.ToLower(string(k.Runes)), "qn")) {
			if r.offerFor && k.Type == tea.KeyRunes && strings.EqualFold(string(k.Runes), "n") {
				r.offerFor = false
				return r, nil
			}
			return r, tea.Quit
		}
	}
	return r, nil
}

func (r runner) formKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if len(r.u.Fields) == 0 {
		r.prepare()
		return r, nil
	}
	f := r.u.Fields[r.field]
	switch k.Type {
	case tea.KeyEsc, tea.KeyCtrlC:
		return r, tea.Quit
	case tea.KeyEnter:
		val := strings.TrimSpace(string(r.input))
		if f.Choices != nil {
			val = ""
			if r.choice < len(r.choices) {
				val = r.choices[r.choice]
			}
		}
		r.vals[f.Key] = val
		r.errText = ""
		r.field++
		r.startField()
		return r, nil
	case tea.KeyUp:
		if f.Choices != nil && r.choice > 0 {
			r.choice--
		}
	case tea.KeyDown:
		if f.Choices != nil && r.choice < len(r.choices)-1 {
			r.choice++
		}
	case tea.KeyBackspace:
		if !f.Bool && f.Choices == nil && len(r.input) > 0 {
			r.input = r.input[:len(r.input)-1]
		}
	case tea.KeySpace, tea.KeyRunes:
		switch {
		case f.Bool:
			s := strings.ToLower(string(k.Runes))
			switch {
			case s == "y":
				r.input = []rune("yes")
			case s == "n":
				r.input = []rune("no")
			case k.Type == tea.KeySpace:
				if string(r.input) == "yes" {
					r.input = []rune("no")
				} else {
					r.input = []rune("yes")
				}
			}
		case f.Choices == nil:
			if len(r.input) < 400 {
				r.input = append(r.input, k.Runes...)
			}
		}
	}
	return r, nil
}

// cleanLine drops control characters so a tool's output cannot move the
// cursor or change colours on the console.
func cleanLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func (r runner) View() string {
	var b strings.Builder
	b.WriteString("\x1b[1;36m " + r.u.Title + "\x1b[0m\n")
	if r.u.Note != "" {
		b.WriteString(" " + r.u.Note + "\n")
	}
	b.WriteString("\n")
	switch r.phase {
	case phaseForm:
		for i, f := range r.u.Fields {
			switch {
			case i < r.field:
				b.WriteString(fmt.Sprintf("  %-22s %s\n", f.Label+":", r.vals[f.Key]))
			case i == r.field:
				if f.Choices != nil {
					cur := "(none)"
					if r.choice < len(r.choices) {
						cur = r.choices[r.choice]
					}
					b.WriteString(fmt.Sprintf("\x1b[1m> %-22s [ %s ]\x1b[0m  (Up/Down)\n", f.Label+":", cur))
				} else if f.Bool {
					b.WriteString(fmt.Sprintf("\x1b[1m> %-22s %s\x1b[0m  (Y/N)\n", f.Label+":", string(r.input)))
				} else {
					b.WriteString(fmt.Sprintf("\x1b[1m> %-22s %s_\x1b[0m\n", f.Label+":", string(r.input)))
				}
			}
		}
		b.WriteString("\n [Enter] next  [Esc] back\n")
	case phaseConfirm:
		for _, f := range r.u.Fields {
			b.WriteString(fmt.Sprintf("  %-22s %s\n", f.Label+":", r.vals[f.Key]))
		}
		mode := ""
		if r.dry {
			mode = " (dry run first, nothing changes)"
		}
		b.WriteString("\n Run this?" + mode + "  (y/N)\n  " + r.commandLine() + "\n")
	default:
		rows := max(r.height-8, 3)
		lines := r.log
		if len(lines) > rows {
			lines = lines[len(lines)-rows:]
		}
		for _, l := range lines {
			b.WriteString("  " + l + "\n")
		}
		b.WriteString("\n")
		if r.phase == phaseRunning {
			if r.stopping {
				b.WriteString(" Stopping...\n")
			} else {
				b.WriteString(" Running " + r.commandLine() + "   [Esc] stop\n")
			}
		} else {
			b.WriteString(" \x1b[1m" + r.result + "\x1b[0m\n")
			if r.offerFor {
				b.WriteString(" That was a dry run. Run it for real? (y/N)\n")
			} else {
				b.WriteString(" [Esc] back\n")
			}
		}
	}
	if r.errText != "" {
		b.WriteString(" \x1b[1;31m" + r.errText + "\x1b[0m\n")
	}
	return b.String()
}
