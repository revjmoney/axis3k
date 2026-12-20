// Package eliza is a small version of Joseph Weizenbaum's 1966 ELIZA
// "DOCTOR" script: a Rogerian therapist that answers by matching keywords
// and reflecting the caller's own words back. ViSiON/2 shipped the same idea
// as its "fake chat" (CHAT.PAS, BBSCHAT.NET): when the sysop did not answer
// a page, the caller got a scripted conversation instead.
//
// A Bot is not safe for concurrent use; each chat session makes its own.
package eliza

import (
	"math/rand"
	"regexp"
	"strings"
)

// rule is one keyword's decomposition patterns, tried in order. Each
// pattern's capture group (if any) is reflected and substituted for "%s" in
// a reassembly picked in turn.
type rule struct {
	keyword string
	rank    int
	decomp  []decomp
}

type decomp struct {
	re          *regexp.Regexp
	reassembles []string
}

func d(pattern string, reassembles ...string) decomp {
	return decomp{re: regexp.MustCompile("(?i)" + pattern), reassembles: reassembles}
}

// reflections swaps first and second person, as the original script did.
var reflections = map[string]string{
	"am": "are", "was": "were", "i": "you", "i'd": "you would", "i've": "you have",
	"i'll": "you will", "my": "your", "are": "am", "you've": "I have",
	"you'll": "I will", "your": "my", "yours": "mine", "you": "me", "me": "you",
	"myself": "yourself", "yourself": "myself", "i'm": "you are", "you're": "I am",
}

// Reflect swaps the persons in s ("I need my coffee" -> "you need your
// coffee") and trims trailing punctuation.
func Reflect(s string) string {
	words := strings.Fields(strings.TrimRight(strings.TrimSpace(s), ".!?,;"))
	out := make([]string, 0, len(words))
	for i := 0; i < len(words); i++ {
		w := strings.ToLower(words[i])
		if w == "you" && i+1 < len(words) && strings.ToLower(words[i+1]) == "are" {
			out = append(out, "I", "am")
			i++
			continue
		}
		if r, ok := reflections[w]; ok {
			out = append(out, r)
			continue
		}
		out = append(out, words[i])
	}
	return strings.Join(out, " ")
}

var rules = []rule{
	{"sorry", 0, []decomp{d(".*", "Please don't apologize.", "Apologies are not necessary.", "What feelings do you have when you apologize?")}},
	{"remember", 60, []decomp{
		d(`.*\bdo you remember (.*)`, "Did you think I would forget %s?", "Why do you think I should recall %s now?"),
		d(`.*\bi remember (.*)`, "Do you often think of %s?", "Does thinking of %s bring anything else to mind?", "Why do you recall %s right now?"),
	}},
	{"dreamt", 3, []decomp{d(`.*\bdreamt (.*)`, "Really, %s?", "Have you ever fantasized %s while you were awake?")}},
	{"dream", 3, []decomp{d(".*", "What does that dream suggest to you?", "Do you dream often?")}},
	{"computer", 50, []decomp{d(".*", "Do computers worry you?", "Why do you mention computers?", "What do you think machines have to do with your problem?", "Don't you think computers can help people?")}},
	{"modem", 50, []decomp{d(".*", "Modems again? Tell me how that makes you feel.", "Do you hear the handshake in your sleep?")}},
	{"bbs", 40, []decomp{d(".*", "What does this board mean to you?", "How long have you been calling boards?", "Do you feel at home here?")}},
	{"sysop", 40, []decomp{d(".*", "Why do you want the SysOp so badly?", "Perhaps I can help you instead of the SysOp.", "What would you say to the SysOp if they were here?")}},
	{"name", 15, []decomp{d(".*", "I am not interested in names.", "Names don't interest me, go on.")}},
	{"hello", 0, []decomp{d(".*", "How do you do. Please state your problem.", "Hi. What seems to be your problem?")}},
	{"hi", 0, []decomp{d(".*", "Hello. What would you like to talk about?")}},
	{"maybe", 0, []decomp{d(".*", "You don't seem quite certain.", "Why the uncertain tone?", "Can't you be more positive?")}},
	{"no", 0, []decomp{d(".*", "Are you saying no just to be negative?", "You are being a bit negative.", "Why not?", "Why 'no'?")}},
	{"always", 1, []decomp{d(".*", "Can you think of a specific example?", "When?", "Really, always?")}},
	{"because", 0, []decomp{d(".*", "Is that the real reason?", "Don't any other reasons come to mind?", "Does that reason seem to explain anything else?")}},
	{"why", 2, []decomp{
		d(`.*\bwhy don'?t you (.*)`, "Do you believe I don't %s?", "Perhaps I will %s in good time.", "Should you %s yourself?"),
		d(`.*\bwhy can'?t i (.*)`, "Do you think you should be able to %s?", "Do you want to be able to %s?"),
		d(".*", "Why do you ask?", "What is it you really want to know?", "What comes to mind when you ask that?"),
	}},
	{"i need", 4, []decomp{d(`.*\bi need (.*)`, "Why do you need %s?", "Would it really help you to get %s?", "Are you sure you need %s?")}},
	{"i want", 4, []decomp{d(`.*\bi want (.*)`, "What would it mean to you if you got %s?", "Why do you want %s?", "Suppose you got %s soon?")}},
	{"i am", 3, []decomp{
		d(`.*\bi am (?:sad|unhappy|depressed|sick)(.*)`, "I am sorry to hear that you are feeling that way.", "Do you think coming here will help you not to feel that way?"),
		d(`.*\bi am (?:happy|glad|elated)(.*)`, "How have I helped you to feel that way?", "What makes you happy just now?"),
		d(`.*\bi am (.*)`, "Did you come to me because you are %s?", "How long have you been %s?", "How do you feel about being %s?", "Do you enjoy being %s?"),
	}},
	{"i'm", 3, []decomp{
		d(`.*\bi'm (?:sad|unhappy|depressed|sick)(.*)`, "I am sorry to hear that you are feeling that way.", "Do you think coming here will help you not to feel that way?"),
		d(`.*\bi'm (?:happy|glad|elated)(.*)`, "How have I helped you to feel that way?", "What makes you happy just now?"),
		d(`.*\bi'm (.*)`, "Did you come to me because you are %s?", "How long have you been %s?"),
	}},
	{"i feel", 3, []decomp{d(`.*\bi feel (.*)`, "Tell me more about such feelings.", "Do you often feel %s?", "Do you enjoy feeling %s?", "Of what does feeling %s remind you?")}},
	{"i can't", 3, []decomp{d(`.*\bi can'?t (.*)`, "How do you know that you can't %s?", "Have you tried?", "Perhaps you could %s now.")}},
	{"i think", 2, []decomp{d(`.*\bi think (.*)`, "Do you really think so?", "But you are not sure %s?", "Do you doubt %s?")}},
	{"you are", 2, []decomp{d(`.*\byou are (.*)`, "What makes you think I am %s?", "Does it please you to believe I am %s?", "Perhaps you would like to be %s.")}},
	{"you", 1, []decomp{d(`.*\byou (.*) me\b.*`, "Why do you think I %s you?", "What makes you think I %s you?", "Really, I %s you?"), d(".*", "We were discussing you, not me.", "Oh, I?", "You're not really talking about me, are you?")}},
	{"mother", 10, []decomp{d(".*", "Tell me more about your family.", "Who else in your family comes to mind?", "What else comes to mind when you think of your mother?")}},
	{"father", 10, []decomp{d(".*", "Your father?", "Does he influence you strongly?", "What else comes to mind when you think of your father?")}},
	{"family", 8, []decomp{d(".*", "Tell me more about your family.", "How do you get along with your family?")}},
	{"friend", 6, []decomp{d(".*", "Why do you bring up the topic of friends?", "Do your friends worry you?", "Are you sure you have any friends?")}},
	{"yes", 0, []decomp{d(".*", "You seem quite positive.", "You are sure.", "I see.", "I understand.")}},
	{"what", 0, []decomp{d(".*", "Why do you ask?", "Does that question interest you?", "What answer would please you most?", "What do you think?")}},
	{"how", 0, []decomp{d(".*", "How do you suppose?", "Perhaps you can answer your own question.", "What is it you're really asking?")}},
	{"can you", 2, []decomp{d(`.*\bcan you (.*)`, "You believe I can %s, don't you?", "You want me to be able to %s.", "Perhaps you would like to be able to %s yourself.")}},
	{"everyone", 2, []decomp{d(".*", "Really, everyone?", "Surely not everyone.", "Can you think of anyone in particular?")}},
}

var fallbacks = []string{
	"Please go on.",
	"I see. Tell me more.",
	"Very interesting.",
	"What does that suggest to you?",
	"Do you feel strongly about discussing such things?",
	"That is quite interesting.",
	"How does that make you feel?",
	"Let's change focus a bit... tell me about your setup.",
}

var myRE = regexp.MustCompile(`(?i)\bmy (.*)`)

// quitWords end a conversation.
var quitWords = map[string]bool{"bye": true, "goodbye": true, "quit": true, "exit": true, "/q": true, "q": true}

// IsQuit reports whether line ends the conversation.
func IsQuit(line string) bool {
	return quitWords[strings.ToLower(strings.TrimSpace(line))]
}

// Bot is one conversation. Reassemblies for each pattern rotate, so the bot
// does not repeat itself on the same input.
type Bot struct {
	rnd     *rand.Rand
	cursors map[string]int
	memory  []string
}

// New starts a conversation. seed fixes the fallback choices, for tests.
func New(seed int64) *Bot {
	return &Bot{rnd: rand.New(rand.NewSource(seed)), cursors: map[string]int{}}
}

// Greeting is the bot's opening line.
func (b *Bot) Greeting() string {
	return "Hello, I'm here. What's on your mind?"
}

// Goodbye is the bot's closing line.
func (b *Bot) Goodbye() string {
	return "Goodbye. It was nice talking to you."
}

// Respond answers one line from the caller.
func (b *Bot) Respond(input string) string {
	in := strings.TrimSpace(input)
	if in == "" {
		return "You are being quiet. Please, say something."
	}
	lower := " " + strings.ToLower(in) + " "
	best := -1
	for i, r := range rules {
		if !containsWord(lower, r.keyword) {
			continue
		}
		if best < 0 || r.rank > rules[best].rank {
			best = i
		}
	}
	if best >= 0 {
		r := rules[best]
		for j, dc := range r.decomp {
			m := dc.re.FindStringSubmatch(in)
			if m == nil {
				continue
			}
			key := r.keyword + "/" + string(rune('a'+j))
			n := b.cursors[key]
			b.cursors[key] = n + 1
			out := dc.reassembles[n%len(dc.reassembles)]
			if strings.Contains(out, "%s") {
				frag := ""
				if len(m) > 1 {
					frag = Reflect(m[1])
				}
				if frag == "" {
					frag = "that"
				}
				out = strings.ReplaceAll(out, "%s", frag)
			}
			if r.keyword == "i want" || r.keyword == "i need" {
				b.remember(in)
			}
			return out
		}
	}
	if m := myRE.FindStringSubmatch(in); m != nil {
		b.remember(m[1])
		return "Your " + Reflect(m[1]) + "?"
	}
	if len(b.memory) > 0 && b.rnd.Intn(3) == 0 {
		m := b.memory[0]
		b.memory = b.memory[1:]
		return "Earlier you said your " + Reflect(m) + ". Tell me more about that."
	}
	return fallbacks[b.rnd.Intn(len(fallbacks))]
}

func (b *Bot) remember(s string) {
	if len(b.memory) < 5 {
		b.memory = append(b.memory, s)
	}
}

// containsWord reports whether padded (" lower text ") holds kw as whole
// words.
func containsWord(padded, kw string) bool {
	idx := 0
	for {
		i := strings.Index(padded[idx:], kw)
		if i < 0 {
			return false
		}
		i += idx
		before := byte(' ')
		if i > 0 {
			before = padded[i-1]
		}
		end := i + len(kw)
		after := byte(' ')
		if end < len(padded) {
			after = padded[end]
		}
		if !isLetter(before) && !isLetter(after) {
			return true
		}
		idx = i + 1
	}
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c == '\'' }
