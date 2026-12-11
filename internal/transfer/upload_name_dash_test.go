package transfer

import "testing"

func TestValidUploadNameRefusesLeadingDash(t *testing.T) {
	for _, n := range []string{"-c", "--tcp-server", "-file.zip"} {
		if ValidUploadName(n) {
			t.Errorf("%q accepted", n)
		}
	}
	if !ValidUploadName("my-file.zip") {
		t.Error("my-file.zip refused")
	}
}
