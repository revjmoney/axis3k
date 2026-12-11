package sysoptools

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// TestHelperProcess is the child the runner tests start: it prints lines,
// sleeps or exits with a code, as RUNNER_CHILD says.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv("RUNNER_CHILD")
	if mode == "" {
		return
	}
	switch mode {
	case "lines":
		fmt.Println("first line")
		fmt.Fprintln(os.Stderr, "second line on stderr")
		fmt.Println("args:", strings.Join(os.Args[3:], " "))
		os.Exit(0)
	case "fail":
		fmt.Println("going wrong")
		os.Exit(3)
	case "sleep":
		fmt.Println("sleeping")
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
}

func childUtility(mode string, dryFirst bool, calls *[]bool) Utility {
	return Utility{
		Title:       "Test",
		DryRunFirst: dryFirst,
		Fields:      []Field{{Label: "Word", Key: "word", Default: "hello"}},
		Args: func(vals map[string]string, dry bool) (string, []string, error) {
			if calls != nil {
				*calls = append(*calls, dry)
			}
			args := []string{"-test.run=TestHelperProcess", "--", vals["word"]}
			if dry {
				args = append(args, "--dry-run")
			}
			return os.Args[0], args, nil
		},
	}
}

// driver runs a model the way Bubble Tea does: commands in the background,
// their messages fed back through one channel that lives for the whole test.
type driver struct {
	t    *testing.T
	m    tea.Model
	msgs chan tea.Msg
}

func newDriver(t *testing.T, m tea.Model) *driver {
	return &driver{t: t, m: m, msgs: make(chan tea.Msg, 256)}
}

func (d *driver) spawn(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		out := cmd()
		if b, ok := out.(tea.BatchMsg); ok {
			for _, c := range b {
				d.spawn(c)
			}
			return
		}
		if out != nil {
			d.msgs <- out
		}
	}()
}

// send feeds msg, then keeps feeding what comes back until stop says so.
func (d *driver) send(msg tea.Msg, stop func(tea.Model) bool) tea.Model {
	d.t.Helper()
	d.msgs <- msg
	deadline := time.After(10 * time.Second)
	for {
		select {
		case next := <-d.msgs:
			var cmd tea.Cmd
			d.m, cmd = d.m.Update(next)
			d.spawn(cmd)
			if stop(d.m) {
				return d.m
			}
		case <-deadline:
			d.t.Fatalf("timed out; view:\n%s", d.m.View())
			return d.m
		}
	}
}

var enter = tea.KeyMsg{Type: tea.KeyEnter}

func viewHas(s string) func(tea.Model) bool {
	return func(m tea.Model) bool { return strings.Contains(m.View(), s) }
}

func TestRunnerStreamsLines(t *testing.T) {
	t.Setenv("RUNNER_CHILD", "lines")
	b := &Board{Root: t.TempDir()}
	d := newDriver(t, b.RunnerModel(childUtility("lines", false, nil)))
	var m tea.Model
	d.m, _ = d.m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = d.send(enter, viewHas("Run this?")) // accept the default word
	m = d.send(keyRune('y'), viewHas("Finished"))
	v := m.View()
	for _, want := range []string{"first line", "second line on stderr", "args: hello", "exit 0"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q:\n%s", want, v)
		}
	}
}

func TestRunnerExitCodeShown(t *testing.T) {
	t.Setenv("RUNNER_CHILD", "fail")
	b := &Board{Root: t.TempDir()}
	d := newDriver(t, b.RunnerModel(childUtility("fail", false, nil)))
	var m tea.Model
	m = d.send(enter, viewHas("Run this?"))
	m = d.send(keyRune('y'), viewHas("Finished"))
	if !strings.Contains(m.View(), "exit 3") {
		t.Errorf("exit code not shown:\n%s", m.View())
	}
}

func TestRunnerEscKillsChild(t *testing.T) {
	t.Setenv("RUNNER_CHILD", "sleep")
	b := &Board{Root: t.TempDir()}
	d := newDriver(t, b.RunnerModel(childUtility("sleep", false, nil)))
	var m tea.Model
	m = d.send(enter, viewHas("Run this?"))
	m = d.send(keyRune('y'), viewHas("sleeping"))
	start := time.Now()
	m = d.send(tea.KeyMsg{Type: tea.KeyEsc}, viewHas("Finished"))
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Esc took %v to stop the child", d)
	}
	if !strings.Contains(m.View(), "Stopped") {
		t.Errorf("view does not say it was stopped:\n%s", m.View())
	}
}

func TestRunnerDryRunThenReal(t *testing.T) {
	t.Setenv("RUNNER_CHILD", "lines")
	var calls []bool
	b := &Board{Root: t.TempDir()}
	d := newDriver(t, b.RunnerModel(childUtility("lines", true, &calls)))
	var m tea.Model
	m = d.send(enter, viewHas("Run this?"))
	m = d.send(keyRune('y'), viewHas("for real"))
	if !strings.Contains(m.View(), "--dry-run") {
		t.Errorf("dry run did not pass --dry-run:\n%s", m.View())
	}
	m = d.send(keyRune('y'), func(m tea.Model) bool {
		return len(calls) == 2 && strings.Contains(m.View(), "Finished (exit 0)") && !strings.Contains(m.View(), "for real")
	})
	if len(calls) != 2 || calls[0] != true || calls[1] != false {
		t.Errorf("Args calls = %v, want [true false]", calls)
	}
}

func TestRunnerQuitWhenDone(t *testing.T) {
	t.Setenv("RUNNER_CHILD", "lines")
	b := &Board{Root: t.TempDir()}
	d := newDriver(t, b.RunnerModel(childUtility("lines", false, nil)))
	var m tea.Model
	m = d.send(enter, viewHas("Run this?"))
	m = d.send(keyRune('y'), viewHas("Finished"))
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("Esc after finishing returned nothing")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("Esc after finishing did not close the screen")
	}
}

func keyRune(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }
