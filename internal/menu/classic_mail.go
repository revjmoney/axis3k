package menu

// ViSiON/2 mail extras: Zippy mail (no subject prompt), e-mail
// announcements shown to whoever writes to you, return receipts, and the
// caller's own QWK per-area cap.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// zippySubject is the subject Zippy mail goes out with, as in ViSiON/2.
const zippySubject = "-----"

// runZippyMail is SENDPRIVMAIL without the subject prompt.
func runZippyMail(c *cmdCtx, args string) (*user.User, string, error) {
	return sendPrivateMail(c, args, true)
}

// --- E-mail announcements ----------------------------------------------------

// showMailAnnouncement shows recipient's announcement, if it has one, to
// someone about to write to them.
func (e *MenuExecutor) showMailAnnouncement(c *cmdCtx, recipient *user.User) {
	if recipient == nil || strings.TrimSpace(recipient.Classic.MailAnnouncement) == "" {
		return
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "\r\n|15%s|07's mail announcement:\r\n", callerText(recipient.Handle))
	for _, line := range strings.Split(recipient.Classic.MailAnnouncement, "\n") {
		sb.WriteString("|11  " + callerText(line) + "\r\n")
	}
	wv(c.terminal, sb.String()+"|07", c.outputMode)
}

// runEmailAnnounce lets a caller create, change or delete the announcement
// shown to anyone who sends them mail (ViSiON/2's e-mail announcement).
func runEmailAnnounce(c *cmdCtx, _ string) (*user.User, string, error) {
	e := c.e
	u := c.currentUser
	if u == nil || c.userManager == nil {
		return u, "", nil
	}
	for {
		current := strings.TrimSpace(u.Classic.MailAnnouncement)
		if current == "" {
			wv(c.terminal, "\r\n|07You have no mail announcement.\r\n", c.outputMode)
		} else {
			e.showMailAnnouncement(c, u)
		}
		prompt := e.Strings().EMailAnnouncement
		if prompt == "" {
			prompt = "|09[|15C|09]reate/change, [|15D|09]elete, [|10Q|09]uit :"
		}
		wv(c.terminal, "\r\n"+prompt+" |15", c.outputMode)
		key, err := getSessionIH(c.s).ReadKey()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, "LOGOFF", io.EOF
			}
			return u, "", err
		}
		k := strings.ToUpper(string(rune(key)))
		switch k {
		case "C":
			wv(c.terminal, fmt.Sprintf("C\r\n|07Enter up to %d lines. A blank line ends it.\r\n", user.MailAnnouncementLines), c.outputMode)
			var lines []string
			for len(lines) < user.MailAnnouncementLines {
				wv(c.terminal, fmt.Sprintf("|08%d: |15", len(lines)+1), c.outputMode)
				line, err := readLineFromSessionIHMax(c.s, c.terminal, 70)
				if err != nil {
					if errors.Is(err, io.EOF) {
						return nil, "LOGOFF", io.EOF
					}
					return u, "", nil
				}
				if strings.TrimSpace(line) == "" {
					break
				}
				lines = append(lines, strings.TrimRight(line, " "))
			}
			if len(lines) == 0 {
				continue
			}
			u.Classic.MailAnnouncement = strings.Join(lines, "\n")
		case "D":
			wv(c.terminal, "D\r\n", c.outputMode)
			if current == "" {
				continue
			}
			u.Classic.MailAnnouncement = ""
		default:
			wv(c.terminal, "Q\r\n", c.outputMode)
			return u, "", nil
		}
		if err := c.userManager.UpdateUser(u); err != nil {
			slog.Error("saving mail announcement", "handle", u.Handle, "error", err)
			wv(c.terminal, "|12Could not save it.|07\r\n", c.outputMode)
			return u, "", nil
		}
		wv(c.terminal, "|10Saved.|07\r\n", c.outputMode)
	}
}

// --- Return receipts ----------------------------------------------------------

// mailReceipt is a sender's request to be told when a private letter is read.
type mailReceipt struct {
	AreaID      int       `json:"areaId"`
	MsgNum      int       `json:"msgNum"`
	SenderID    int       `json:"senderId"`
	Sender      string    `json:"sender"`
	RecipientID int       `json:"recipientId"`
	Recipient   string    `json:"recipient"`
	Subject     string    `json:"subject"`
	Sent        time.Time `json:"sent"`
}

var receiptsMu sync.Mutex

func receiptsPath(dataDir string) string { return filepath.Join(dataDir, "mail_receipts.json") }

func loadReceipts(dataDir string) []mailReceipt {
	b, err := os.ReadFile(receiptsPath(dataDir))
	if err != nil {
		return nil
	}
	var out []mailReceipt
	if err := json.Unmarshal(b, &out); err != nil {
		slog.Warn("mail_receipts.json unreadable", "error", err)
		return nil
	}
	return out
}

func saveReceipts(dataDir string, list []mailReceipt) error {
	if len(list) == 0 {
		err := os.Remove(receiptsPath(dataDir))
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := receiptsPath(dataDir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, receiptsPath(dataDir))
}

// askReadReceipt offers the sender of private letter msgNum a return
// receipt and records the request on yes. The letter is already saved, so
// a hang-up here is not an error.
func (e *MenuExecutor) askReadReceipt(c *cmdCtx, areaID, msgNum int, sender, recipient *user.User, subject string) {
	if sender == nil || recipient == nil || recipient.ID <= 0 || msgNum <= 0 {
		return
	}
	prompt := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(e.Strings().NotifyEMail), "@"))
	if prompt == "" {
		prompt = "|07Return receipt?"
	}
	yes, err := e.PromptYesNoString(c.s, c.terminal, "\r\n"+prompt+" ", c.outputMode, c.nodeNumber, c.termWidth, c.termHeight, false)
	if err != nil || !yes {
		return
	}
	receiptsMu.Lock()
	defer receiptsMu.Unlock()
	list := append(loadReceipts(e.dataDir()), mailReceipt{
		AreaID: areaID, MsgNum: msgNum, SenderID: sender.ID, Sender: sender.Handle,
		RecipientID: recipient.ID, Recipient: recipient.Handle, Subject: subject, Sent: time.Now(),
	})
	if err := saveReceipts(e.dataDir(), list); err != nil {
		slog.Error("saving return receipt request", "error", err)
		return
	}
	wv(c.terminal, "|10You'll get a receipt when it's read.|07\r\n", c.outputMode)
}

// deliverReadReceipts sends a return receipt for every letter to reader in
// areaID that reader has now read past.
func (e *MenuExecutor) deliverReadReceipts(areaID int, reader *user.User) int {
	if reader == nil || e.MessageMgr == nil {
		return 0
	}
	receiptsMu.Lock()
	defer receiptsMu.Unlock()
	list := loadReceipts(e.dataDir())
	if len(list) == 0 {
		return 0
	}
	lastRead, err := e.MessageMgr.GetLastRead(areaID, reader.Handle)
	if err != nil {
		return 0
	}
	keep := list[:0]
	sent := 0
	for _, r := range list {
		if r.AreaID != areaID || r.RecipientID != reader.ID || r.MsgNum > lastRead {
			keep = append(keep, r)
			continue
		}
		body := fmt.Sprintf("Your letter to %s, \"%s\", sent %s, was read on %s.\r",
			r.Recipient, r.Subject, boardTime(r.Sent).Format("01/02/06 3:04 pm"), e.boardNow().Format("01/02/06 3:04 pm"))
		if _, err := e.MessageMgr.Post(areaID, reader.Handle, r.Sender, "Return receipt: "+r.Subject, body,
			message.PostOptions{Private: true, RecipientID: r.SenderID}); err != nil {
			slog.Warn("sending return receipt", "error", err)
			keep = append(keep, r)
			continue
		}
		sent++
	}
	if sent > 0 {
		if err := saveReceipts(e.dataDir(), keep); err != nil {
			slog.Error("saving return receipts", "error", err)
		}
	}
	return sent
}

// --- QWK per-area cap ---------------------------------------------------------

// qwkMaxPerArea is the per-area message cap for u's QWK packets: the lower
// of classic.json's maxQwkPerArea and u's own setting, 0 for the default.
func (e *MenuExecutor) qwkMaxPerArea(u *user.User) int {
	board := e.classicConfig().MaxQwkPerArea
	own := 0
	if u != nil {
		own = u.Classic.QwkMaxPerArea
	}
	switch {
	case board > 0 && own > 0:
		return min(board, own)
	case own > 0:
		return own
	default:
		return max(board, 0)
	}
}

// runCfgQwkMax sets the caller's own cap on messages per area in a QWK
// packet (0 for the board's).
func runCfgQwkMax(c *cmdCtx, args string) (*user.User, string, error) {
	u := c.currentUser
	if u == nil || c.userManager == nil {
		return u, "", nil
	}
	input := strings.TrimSpace(args)
	if input == "" {
		cur := "board default"
		if u.Classic.QwkMaxPerArea > 0 {
			cur = strconv.Itoa(u.Classic.QwkMaxPerArea)
		}
		wv(c.terminal, "\r\n|07Most messages per area in a QWK packet |08(|15now "+cur+"|08, |150|08=board default)|07: |15", c.outputMode)
		line, err := readLineFromSessionIHMax(c.s, c.terminal, 5)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, "LOGOFF", io.EOF
			}
			return u, "", nil
		}
		input = strings.TrimSpace(line)
		if input == "" {
			return u, "", nil
		}
	}
	n, err := strconv.Atoi(input)
	if err != nil || n < 0 || n > 10000 {
		wv(c.terminal, "\r\n|12Enter a number from 0 to 10000.|07\r\n", c.outputMode)
		return u, "", nil
	}
	u.Classic.QwkMaxPerArea = n
	if err := c.userManager.UpdateUser(u); err != nil {
		slog.Error("saving QWK cap", "handle", u.Handle, "error", err)
		return u, "", nil
	}
	wv(c.terminal, "\r\n|10Saved.|07\r\n", c.outputMode)
	return u, "", nil
}
