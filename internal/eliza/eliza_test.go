package eliza

import (
	"strings"
	"testing"
)

func TestReflect(t *testing.T) {
	cases := map[string]string{
		"I need my coffee.":    "you need your coffee",
		"you are mean to me!":  "I am mean to you",
		"  ":                   "",
		"I'm tired of myself?": "you are tired of yourself",
	}
	for in, want := range cases {
		if got := Reflect(in); got != want {
			t.Errorf("Reflect(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRespondKeywords(t *testing.T) {
	b := New(1)
	checks := []struct{ in, want string }{
		{"I need a new modem", "modem"},
		{"I need a vacation", "Why do you need a vacation?"},
		{"I need a vacation", "Would it really help you to get a vacation?"},
		{"I am tired", "Did you come to me because you are tired?"},
		{"I'm sad today", "sorry to hear"},
		{"my mother calls me", "family"},
		{"Can you fix my board", "You believe I can fix your board"},
		{"you are a computer", "computers"},
		{"Where is the sysop?", "SysOp"},
		{"why don't you answer", "Do you believe I don't answer?"},
		{"sorry", "apologize"},
		{"yes", "positive"},
		{"no", "negative"},
		{"", "quiet"},
		{"I feel lost", "feelings"},
		{"I remember the old days", "Do you often think of the old days?"},
		{"I think so", "really think so"},
		{"I can't log on", "How do you know that you can't log on?"},
		{"everyone hates me", "everyone"},
		{"hello there", "How do you do"},
		{"maybe", "certain"},
		{"I want root", "What would it mean to you if you got root?"},
		{"i dreamt of 2400 baud", "Really, of 2400 baud?"},
		{"how", "suppose"},
		{"what is this", "Why do you ask?"},
		{"my cat ate the cable", "Your cat ate the cable?"},
		{"always crashing", "specific example"},
		{"because it is late", "real reason"},
		{"my friend calls here", "friends"},
		{"my father built dies", "father"},
		{"call me by name", "names"},
		{"do you remember the BBS", "Did you think I would forget the BBS?"},
		{"why can't i win", "Do you think you should be able to win?"},
		{"you hate me", "Why do you think I hate you?"},
		{"hi", "Hello"},
		{"I'm happy now", "helped you"},
		{"I'm cold", "because you are cold"},
		{"I am happy", "helped you"},
		{"I am sick", "sorry to hear"},
		{"a dream again", "dream"},
	}
	for _, c := range checks {
		got := b.Respond(c.in)
		if !strings.Contains(strings.ToLower(got), strings.ToLower(c.want)) {
			t.Errorf("Respond(%q) = %q, want it to contain %q", c.in, got, c.want)
		}
	}
}

func TestFallbackAndMemory(t *testing.T) {
	b := New(42)
	b.remember("printer jams")
	seen := map[string]bool{}
	for i := 0; i < 30; i++ {
		seen[b.Respond("blorp zib")] = true
	}
	if len(seen) < 2 {
		t.Errorf("fallbacks never varied: %v", seen)
	}
	memoryUsed := false
	for s := range seen {
		if strings.Contains(s, "Earlier you said") {
			memoryUsed = true
		}
	}
	if !memoryUsed {
		t.Error("memory never recalled")
	}
	for i := 0; i < 10; i++ {
		b.remember("x")
	}
	if len(b.memory) > 5 {
		t.Errorf("memory grew to %d", len(b.memory))
	}
}

func TestQuitAndLines(t *testing.T) {
	for _, q := range []string{"bye", " Goodbye ", "QUIT", "/q"} {
		if !IsQuit(q) {
			t.Errorf("IsQuit(%q) = false", q)
		}
	}
	if IsQuit("hello") {
		t.Error("hello quits")
	}
	b := New(0)
	if b.Greeting() == "" || b.Goodbye() == "" {
		t.Error("blank greeting/goodbye")
	}
}

func TestContainsWord(t *testing.T) {
	if containsWord(" this is history ", "hi") {
		t.Error("hi matched inside history/this")
	}
	if !containsWord(" oh hi there ", "hi") {
		t.Error("hi not matched")
	}
	if !containsWord("hi", "hi") {
		t.Error("hi alone not matched")
	}
}
