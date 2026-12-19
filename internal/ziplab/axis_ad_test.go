package ziplab

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	configtemplates "github.com/ViSiON-3/vision-3-bbs/templates/configs"
)

// The shipped ad file: CP437 text with CRLF line ends, no wider than 45
// columns, naming the board, with no placeholders left in it.
func TestShippedAdFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "ziplab", "AXIS3K.BBS"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(data, []byte("\r\n")) || bytes.Count(data, []byte("\n")) != bytes.Count(data, []byte("\r\n")) {
		t.Error("AXIS3K.BBS lines do not all end in CRLF")
	}
	for i, line := range bytes.Split(bytes.TrimSuffix(data, []byte("\r\n")), []byte("\r\n")) {
		if len(line) > 45 {
			t.Errorf("line %d is %d columns", i+1, len(line))
		}
	}
	for _, want := range []string{"AXiS/3K Underground BBS", "axisunderground.hopto.org:2322", "Rev. J. Money"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("AXIS3K.BBS does not say %q", want)
		}
	}
	if bytes.Contains(data, []byte("^")) || bytes.Contains(bytes.ToUpper(data), []byte("VISION")) {
		t.Error("AXIS3K.BBS has a placeholder or old branding")
	}
	remove, err := os.ReadFile(filepath.Join("..", "..", "ziplab", "REMOVE.TXT"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AXIS3K.BBS", "BBS.AD"} {
		if !bytes.Contains(remove, []byte("\n"+name)) {
			t.Errorf("REMOVE.TXT does not strip %s", name)
		}
	}
}

// The shipped ziplab.json and DefaultConfig add the same ad file.
func TestTemplateIncludeFileMatchesDefault(t *testing.T) {
	data, err := configtemplates.FS.ReadFile("ziplab.json")
	if err != nil {
		t.Fatal(err)
	}
	var tpl Config
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	def := DefaultConfig()
	if tpl.Steps.IncludeFile.FilePath != def.Steps.IncludeFile.FilePath || def.Steps.IncludeFile.FilePath != "AXIS3K.BBS" {
		t.Errorf("template includes %q, DefaultConfig %q", tpl.Steps.IncludeFile.FilePath, def.Steps.IncludeFile.FilePath)
	}
	if tpl.Steps.AddComment.CommentFile != def.Steps.AddComment.CommentFile {
		t.Errorf("template comment %q, DefaultConfig %q", tpl.Steps.AddComment.CommentFile, def.Steps.AddComment.CommentFile)
	}
}
