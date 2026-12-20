package menu

import (
	"errors"
	"io"
	"time"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/discord"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// discordPostLevel is the lowest access level that may push a message to
// Discord with DISCORDPOST. The Chat menu also gates the entry with S50.
const discordPostLevel = 50

// runDiscordPost asks the caller for one line and queues it for the
// board's Discord webhook. Mapped to menu command "DISCORDPOST".
func runDiscordPost(c *cmdCtx, args string) (*user.User, string, error) {
	e := c.e
	if c.currentUser == nil {
		return nil, "", nil
	}
	if c.currentUser.AccessLevel < discordPostLevel {
		e.writeString(c.terminal, c.outputMode, "\r\n|12You need level 50 or higher to post to Discord.|07\r\n")
		return nil, "", nil
	}
	if !e.Discord.UserMessagesAllowed() {
		e.writeString(c.terminal, c.outputMode, "\r\n|07Discord posting is not set up on this board right now.|07\r\n")
		return nil, "", nil
	}

	e.writeStringf(c.terminal, c.outputMode, "\r\n|15Message to post to |09Discord|15 (up to %d characters, blank cancels):|07\r\n|11> |15", config.DiscordUserMessageMax)
	line, err := readLineFromSessionIHMax(c.s, c.terminal, config.DiscordUserMessageMax)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, "LOGOFF", io.EOF
		}
		return nil, "", err
	}
	text := discord.Clean(line)
	if text == "" {
		e.writeString(c.terminal, c.outputMode, "\r\n|07Nothing posted.|07\r\n")
		return nil, "", nil
	}
	if utf8.RuneCountInString(text) > config.DiscordUserMessageMax {
		text = string([]rune(text)[:config.DiscordUserMessageMax])
	}

	e.writeStringf(c.terminal, c.outputMode, "\r\n|07Post to Discord: |15%s|07\r\n", text)
	yes, err := e.PromptYesNo(c.s, c.terminal, "|07Send it? ", c.outputMode, c.nodeNumber, c.termWidth, c.termHeight, true)
	if err != nil {
		if logoffIfDisconnected(err) {
			return nil, "LOGOFF", io.EOF
		}
		return nil, "", nil
	}
	if !yes {
		e.writeString(c.terminal, c.outputMode, "\r\n|07Nothing posted.|07\r\n")
		return nil, "", nil
	}

	wait, err := e.Discord.PostUserMessage(c.currentUser.Handle, text)
	switch {
	case errors.Is(err, discord.ErrRateLimited):
		secs := int((wait + time.Second - 1) / time.Second)
		e.writeStringf(c.terminal, c.outputMode, "\r\n|14Please wait %d second(s) before posting to Discord again.|07\r\n", secs)
	case err != nil:
		e.writeString(c.terminal, c.outputMode, "\r\n|07Discord posting is not set up on this board right now.|07\r\n")
	default:
		e.writeString(c.terminal, c.outputMode, "\r\n|10Your message is on its way to Discord.|07\r\n")
	}
	return nil, "", nil
}
