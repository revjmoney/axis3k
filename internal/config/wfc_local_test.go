package config

import "testing"

func TestLocalLoginDefaultOn(t *testing.T) {
	var c ServerConfig
	if !c.LocalLoginOn() {
		t.Error("unset wfcLocalLogin: want on")
	}
	off := false
	c.WFCLocalLogin = &off
	if c.LocalLoginOn() {
		t.Error("wfcLocalLogin false: want off")
	}
}
