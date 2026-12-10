package main

import (
	"bytes"
	"testing"
)

func TestTelnetFilterStripsCommandsAcrossReads(t *testing.T) {
	var f telnetFilter
	got := f.filter([]byte{'A', iac, will, 1, 'B', iac})
	got = append(got, f.filter([]byte{iac, 'C', iac, sb, 24, 1, iac, se, 'D'})...)
	if want := []byte{'A', 'B', iac, 'C', 'D'}; !bytes.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestEscapeIACDoublesFF(t *testing.T) {
	if got := escapeIAC([]byte{'x', iac, 'y'}); !bytes.Equal(got, []byte{'x', iac, iac, 'y'}) {
		t.Fatalf("got %v", got)
	}
	in := []byte("plain")
	if got := escapeIAC(in); !bytes.Equal(got, in) {
		t.Fatalf("got %v", got)
	}
}
