package ziplab

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ClamAVUpdatedToken is the placeholder ZIPLAB.ANS may carry where the
// date and time of the last ClamAV definition update should be shown.
const ClamAVUpdatedToken = "@CLAMAV_UPDATED@"

// clamAVDatabaseDir is where freshclam keeps the ClamAV definition files.
var clamAVDatabaseDir = "/var/lib/clamav"

var clamAVDatabaseFiles = []string{
	"daily.cld", "daily.cvd",
	"main.cld", "main.cvd",
	"bytecode.cld", "bytecode.cvd",
}

// ClamAVUpdatedText is the modification time of the newest ClamAV
// definition file in the database directory, in the server's local time,
// as "01/02/06 03:04pm". It is "unknown" when none of the files can be read.
func ClamAVUpdatedText() string {
	var newest time.Time
	for _, name := range clamAVDatabaseFiles {
		fi, err := os.Stat(filepath.Join(clamAVDatabaseDir, name))
		if err != nil || fi.IsDir() {
			continue
		}
		if fi.ModTime().After(newest) {
			newest = fi.ModTime()
		}
	}
	if newest.IsZero() {
		return "unknown"
	}
	return strings.ToLower(newest.Local().Format("01/02/06 03:04PM"))
}

// FillClamAVUpdated replaces every ClamAVUpdatedToken in art with
// ClamAVUpdatedText, padded with spaces to the token's width so the
// columns after it on the row stay where the art put them. Art without
// the token is returned unchanged.
func FillClamAVUpdated(art []byte) []byte {
	token := []byte(ClamAVUpdatedToken)
	if !bytes.Contains(art, token) {
		return art
	}
	text := ClamAVUpdatedText()
	if len(text) < len(token) {
		text += strings.Repeat(" ", len(token)-len(text))
	}
	return bytes.ReplaceAll(art, token, []byte(text))
}
