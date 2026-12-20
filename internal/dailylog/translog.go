package dailylog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// TransferLogFile is the transfer log, one JSON object a line, under the
// board's data/logs folder.
const TransferLogFile = "transfers.jsonl"

// Transfer is one upload or download in the transfer log.
type Transfer struct {
	Time   time.Time `json:"time"`
	Node   int       `json:"node,omitempty"`
	Handle string    `json:"handle"`
	UserID int       `json:"userId,omitempty"`
	// Dir is "UL" for an upload and "DL" for a download.
	Dir   string `json:"dir"`
	File  string `json:"file"`
	Area  string `json:"area,omitempty"`
	Bytes int64  `json:"bytes"`
}

// TransferLogPath is the transfer log's path for dataDir.
func TransferLogPath(dataDir string) string {
	return filepath.Join(dataDir, "logs", TransferLogFile)
}

// AppendTransfer adds t to the transfer log, keeping the newest keep
// entries (all of them when keep is 0 or less).
func AppendTransfer(dataDir string, t Transfer, keep int) error {
	mu.Lock()
	defer mu.Unlock()
	if t.Time.IsZero() {
		t.Time = Now()
	}
	line, err := json.Marshal(t)
	if err != nil {
		return err
	}
	path := TransferLogPath(dataDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	lines := bytes.Split(bytes.TrimRight(existing, "\n"), []byte("\n"))
	if len(existing) == 0 {
		lines = nil
	}
	lines = append(lines, line)
	if keep > 0 && len(lines) > keep {
		lines = lines[len(lines)-keep:]
	}
	return writeAtomic(path, append(bytes.Join(lines, []byte("\n")), '\n'))
}

// Transfers returns the transfer log, newest first. Lines that do not parse
// are skipped.
func Transfers(dataDir string) ([]Transfer, error) {
	mu.Lock()
	defer mu.Unlock()
	f, err := os.Open(TransferLogPath(dataDir))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []Transfer
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var t Transfer
		if json.Unmarshal(sc.Bytes(), &t) == nil && t.Dir != "" {
			out = append(out, t)
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, sc.Err()
}
