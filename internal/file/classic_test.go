package file

import "testing"

func TestSendToAllows(t *testing.T) {
	open := FileRecord{UploadedByID: 7}
	if !open.SendToAllows(1, "Anyone") {
		t.Error("public file refused")
	}
	priv := FileRecord{SendTo: " Bob ", UploadedByID: 7}
	for _, tc := range []struct {
		id     int
		handle string
		want   bool
	}{
		{2, "bob", true},
		{2, "BOB ", true},
		{7, "Uploader", true},
		{3, "Carol", false},
		{0, "", false},
	} {
		if got := priv.SendToAllows(tc.id, tc.handle); got != tc.want {
			t.Errorf("SendToAllows(%d,%q) = %v", tc.id, tc.handle, got)
		}
	}
}

func TestFilePassword(t *testing.T) {
	h, err := HashFilePassword("  ")
	if err != nil || h != "" {
		t.Fatalf("blank = %q %v", h, err)
	}
	r := FileRecord{}
	if r.HasPassword() || !r.PasswordMatches("anything") {
		t.Error("no password should match")
	}
	h, err = HashFilePassword("secret")
	if err != nil || h == "" || h == "secret" {
		t.Fatalf("hash = %q %v", h, err)
	}
	r.PasswordHash = h
	if !r.HasPassword() || !r.PasswordMatches("secret") || !r.PasswordMatches(" secret ") || r.PasswordMatches("Secret") {
		t.Error("password check wrong")
	}
	long := make([]byte, 80)
	for i := range long {
		long[i] = 'x'
	}
	if _, err := HashFilePassword(string(long)); err == nil {
		t.Error("80-byte password should be refused by bcrypt")
	}
}
