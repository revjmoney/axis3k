package nal

import (
	"errors"
	"reflect"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func ho(old, nw string) protocol.CoordHandover {
	return protocol.CoordHandover{OldKeyB64: old, NewKeyB64: nw}
}

func TestCheckChainShape(t *testing.T) {
	if err := CheckChainShape(nil); err == nil {
		t.Error("empty chain accepted")
	}
	long := make([]protocol.CoordHandover, MaxHandoverSteps+1)
	if err := CheckChainShape(long); err == nil {
		t.Error("too long chain accepted")
	}
	if err := CheckChainShape([]protocol.CoordHandover{ho("A", "B"), ho("C", "D")}); !errors.Is(err, ErrChainNotJoined) {
		t.Errorf("unjoined = %v", err)
	}
	if err := CheckChainShape([]protocol.CoordHandover{ho("A", "B"), ho("B", "A")}); !errors.Is(err, ErrChainRepeatsKey) {
		t.Errorf("repeat = %v", err)
	}
	if err := CheckChainShape([]protocol.CoordHandover{ho("A", "B"), ho("B", "C")}); err != nil {
		t.Errorf("good chain = %v", err)
	}
}

func TestCoordKeyPath(t *testing.T) {
	if got := CoordKeyPath("A", nil); !reflect.DeepEqual(got, []string{"A"}) {
		t.Errorf("no handovers = %v", got)
	}
	hs := []protocol.CoordHandover{ho("B", "C"), ho("A", "B"), ho("C", "A"), ho("X", "Y")}
	if got := CoordKeyPath("A", hs); !reflect.DeepEqual(got, []string{"A", "B", "C"}) {
		t.Errorf("path = %v", got)
	}
}

func TestCheckPostedChain(t *testing.T) {
	held := []protocol.CoordHandover{ho("A", "B")}

	// All links held: a repeat.
	if c, err := CheckPostedChain("A", held, []protocol.CoordHandover{ho("A", "B")}, nil, "B"); err != nil || len(c.Fresh) != 0 {
		t.Errorf("repeat = %+v %v", c, err)
	}
	// Follows the key in force.
	c, err := CheckPostedChain("A", held, []protocol.CoordHandover{ho("A", "B"), ho("B", "C")}, nil, "B")
	if err != nil || len(c.Fresh) != 1 || c.FromPrevSigners {
		t.Errorf("in force = %+v %v", c, err)
	}
	// Not signed by the key in force.
	if _, err := CheckPostedChain("A", held, []protocol.CoordHandover{ho("X", "Z")}, nil, "B"); !errors.Is(err, ErrChainNotInForce) {
		t.Errorf("not in force = %v", err)
	}
	// Back to a used key.
	if _, err := CheckPostedChain("A", held, []protocol.CoordHandover{ho("B", "A")}, nil, "B"); !errors.Is(err, ErrChainUsedKey) {
		t.Errorf("used key = %v", err)
	}
	// Back to a previous signer.
	if _, err := CheckPostedChain("A", held, []protocol.CoordHandover{ho("B", "P")}, []string{"P"}, "B"); !errors.Is(err, ErrChainUsedKey) {
		t.Errorf("previous signer = %v", err)
	}
	// The hub switched to its own new key: only a handover to it passes.
	if _, err := CheckPostedChain("A", nil, []protocol.CoordHandover{ho("A", "Q")}, nil, "H"); !errors.Is(err, ErrChainNotToHub) {
		t.Errorf("not to hub = %v", err)
	}
	if c, err := CheckPostedChain("A", nil, []protocol.CoordHandover{ho("A", "H")}, nil, "H"); err != nil || len(c.Fresh) != 1 {
		t.Errorf("to hub = %+v %v", c, err)
	}
}

func TestCheckPostedChainFromPrevSigners(t *testing.T) {
	// The hub ran P1, then P2 (the stored NAL's key), and now runs H.
	chain := []protocol.CoordHandover{ho("P1", "P2"), ho("P2", "H")}
	c, err := CheckPostedChain("P2", nil, chain, []string{"P1"}, "H")
	if err != nil || !c.FromPrevSigners || len(c.Fresh) != 2 {
		t.Errorf("late chain = %+v %v", c, err)
	}
	// The NAL already carries the hub's key.
	c, err = CheckPostedChain("H", nil, []protocol.CoordHandover{ho("P1", "H")}, []string{"P1", "H2"}, "H")
	if err != nil || !c.FromPrevSigners {
		t.Errorf("nal is hub's = %+v %v", c, err)
	}

	for name, tc := range map[string]struct {
		nal   string
		held  []protocol.CoordHandover
		chain []protocol.CoordHandover
		prev  []string
		hub   string
	}{
		"held":         {"P2", []protocol.CoordHandover{ho("Z", "Y")}, chain, []string{"P1"}, "H"},
		"no hub":       {"P2", nil, chain, []string{"P1"}, ""},
		"not to hub":   {"P2", nil, []protocol.CoordHandover{ho("P2", "Q")}, []string{"P1"}, "H"},
		"not from nal": {"P2", nil, []protocol.CoordHandover{ho("P1", "H")}, []string{"P1"}, "H"},
		"hub was used": {"P2", nil, chain, []string{"H"}, "H"},
		"out of order": {"P2", nil, []protocol.CoordHandover{ho("P2", "P1"), ho("P1", "H")}, []string{"P1"}, "H"},
		"stranger":     {"P2", nil, []protocol.CoordHandover{ho("S", "P2"), ho("P2", "H")}, []string{"P1"}, "H"},
	} {
		if fromPrevSigners(tc.nal, tc.held, tc.chain, tc.prev, tc.hub) {
			t.Errorf("%s: accepted as a late chain", name)
		}
	}
}

func TestHandoverHelpers(t *testing.T) {
	hs := []protocol.CoordHandover{ho("A", "B")}
	if !handoverUsesKey(hs, "A") || !handoverUsesKey(hs, "B") || handoverUsesKey(hs, "C") {
		t.Error("handoverUsesKey")
	}
	if hubSwitched("A", hs, "B") || !hubSwitched("A", hs, "C") || hubSwitched("A", hs, "") || hubSwitched("A", hs, "A") {
		t.Error("hubSwitched")
	}
	if !returnsToSigner(hs, []string{"B"}) || returnsToSigner(hs, []string{"A"}) {
		t.Error("returnsToSigner")
	}
	h := ho("A", "B")
	if !holdsHandover(hs, &h) {
		t.Error("holdsHandover")
	}
}
