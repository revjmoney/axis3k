package menu

import (
	"bytes"
	"sort"
	"strconv"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// AXiS/3K: the AXIS looks put the board's name, the sysop, the caller's node
// and a few caller fields (|UH, |DATE, |CALLS ...) in their screens. Upstream
// fills these in prompts but not in menu art, so each place that draws a
// whole screen passes its art through here first. node 0 means the drawing
// path does not know the node, and u nil means no caller yet (Guest).
func (e *MenuExecutor) axisArtTokens(art []byte, node int, u *user.User) []byte {
	if !bytes.Contains(art, []byte("|")) {
		return art
	}
	cfg := e.GetServerConfig()
	now := config.NowIn(cfg.Timezone)
	n := ""
	if node > 0 {
		n = strconv.Itoa(node)
	}
	ph := map[string]string{
		"|BN": cfg.BoardName, "|SYSOPNAME": cfg.SysOpName, "|NODE": n,
		"|DATE": now.Format("01/02/06"), "|TIME": now.Format("3:04 pm"),
		"|UH": "Guest", "|ALIAS": "Guest", "|HANDLE": "Guest", "|LEVEL": "0",
		"|NAME": "", "|GL": "", "|UN": "", "|UPLDS": "0", "|DNLDS": "0",
		"|POSTS": "0", "|CALLS": "0", "|LCALL": "Never",
	}
	e.addClassicMCI(ph, nil, nil, u, time.Time{})
	applyUserPlaceholders(ph, u)
	keys := make([]string, 0, len(ph))
	for k := range ph {
		if bytes.Contains(art, []byte(k)) {
			keys = append(keys, k)
		}
	}
	// Longest first, so |UN never eats the start of a longer code.
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	for _, k := range keys {
		art = bytes.ReplaceAll(art, []byte(k), []byte(toCP437Safe(ph[k])))
	}
	return art
}
