package ddns

import (
	"strings"
	"testing"
)

func TestParseResponse(t *testing.T) {
	cases := []struct {
		body      string
		code, ip  string
		ok, fatal bool
		errPart   string
	}{
		{"good 1.2.3.4", "good", "1.2.3.4", true, false, ""},
		{"nochg 1.2.3.4\r\n", "nochg", "1.2.3.4", true, false, ""},
		{"good 1.2.3.4\nnochg 1.2.3.4", "good", "1.2.3.4", true, false, ""},
		{"good 1.2.3.4\nnohost", "nohost", "", false, true, "not in this No-IP account"},
		{"BADAUTH", "badauth", "", false, true, "username or password"},
		{"badagent", "badagent", "", false, true, "blocked this update client"},
		{"!donator", "!donator", "", false, true, "lacks a feature"},
		{"abuse", "abuse", "", false, true, "blocked updates"},
		{"911", "911", "", false, false, "server problem"},
		{"good 1.2.3.4\n911", "911", "", false, false, "server problem"},
		{"something odd", "something", "odd", false, false, "unexpected No-IP answer"},
		{"", "", "", false, false, "empty answer"},
		{"\n \n", "", "", false, false, "empty answer"},
	}
	for _, c := range cases {
		r := ParseResponse(c.body)
		if r.Code != c.code || r.IP != c.ip || r.OK() != c.ok || r.Fatal() != c.fatal {
			t.Errorf("%q: %+v ok=%v fatal=%v", c.body, r, r.OK(), r.Fatal())
		}
		err := r.Err()
		if c.errPart == "" {
			if err != nil {
				t.Errorf("%q: unexpected error %v", c.body, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.errPart) {
			t.Errorf("%q: error %v, want %q", c.body, err, c.errPart)
		}
	}
	if truncate("abcdef", 3) != "abc..." || truncate("ab", 3) != "ab" {
		t.Error("truncate")
	}
}
