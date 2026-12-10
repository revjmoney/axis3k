package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/sysoptools"
)

func TestParseConnect(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantUser string
		wantAddr string
		wantErr  bool
	}{
		{
			name:     "valid ssh URL",
			input:    "ssh://sysop@bbs.example.com:6023",
			wantUser: "sysop",
			wantAddr: "bbs.example.com:6023",
			wantErr:  false,
		},
		{
			name:    "non-ssh scheme",
			input:   "http://sysop@bbs.example.com:6023",
			wantErr: true,
		},
		{
			name:    "missing user",
			input:   "ssh://bbs.example.com:6023",
			wantErr: true,
		},
		{
			name:    "missing port",
			input:   "ssh://sysop@bbs.example.com",
			wantErr: true,
		},
		{
			name:    "missing host",
			input:   "ssh://sysop@:6023",
			wantErr: true,
		},
		{
			name:    "empty string",
			input:   "",
			wantErr: true,
		},
		{
			name:     "IPv6 bracketed address",
			input:    "ssh://sysop@[2001:db8::1]:6023",
			wantUser: "sysop",
			wantAddr: "[2001:db8::1]:6023",
			wantErr:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			user, addr, err := parseConnect(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseConnect(%q) = (%q, %q, nil); want error", tc.input, user, addr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseConnect(%q) error: %v", tc.input, err)
			}
			if user != tc.wantUser {
				t.Errorf("parseConnect(%q) user = %q; want %q", tc.input, user, tc.wantUser)
			}
			if addr != tc.wantAddr {
				t.Errorf("parseConnect(%q) addr = %q; want %q", tc.input, addr, tc.wantAddr)
			}
		})
	}
}

func TestBoardFlagOptional(t *testing.T) {
	var warn strings.Builder
	tools, pw := boardTools("", &warn)
	if tools != nil || pw != nil || warn.Len() != 0 {
		t.Errorf("no --board: tools set %v, pw %v, warning %q", tools != nil, pw, warn.String())
	}
}

func TestBoardFlagBad(t *testing.T) {
	var warn strings.Builder
	tools, pw := boardTools(filepath.Join(t.TempDir(), "nope"), &warn)
	if tools != nil || pw != nil {
		t.Error("a missing board gave tools")
	}
	if !strings.Contains(warn.String(), "--board") {
		t.Errorf("warning = %q", warn.String())
	}
}

func TestToolItemsKeys(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	b, err := sysoptools.Open(filepath.Join(root, "templates"))
	if err != nil {
		t.Skip("no template board to open:", err)
	}
	seen := map[rune]bool{}
	for _, it := range toolItems(b) {
		if seen[it.Key] {
			t.Errorf("key %c used twice", it.Key)
		}
		seen[it.Key] = true
	}
	for _, k := range "BUSMFIRAGXK" {
		if !seen[k] {
			t.Errorf("no tool on %c", k)
		}
	}
}
