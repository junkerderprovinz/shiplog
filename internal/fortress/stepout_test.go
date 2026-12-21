package fortress

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/phrase"
)

func TestShipLogStepsOutAndRejoinsWithoutThePhrase(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fortress")
	_, w, err := phrase.New()
	if err != nil {
		t.Fatal(err)
	}
	d := &Door{Dir: dir, App: shiplog, Device: "Tower", Relay: "off"}
	t.Cleanup(func() { _ = d.Close() })
	if err := d.StepOut(); !errors.Is(err, ErrNotMember) {
		t.Errorf("stepping out of no fortress = %v, want ErrNotMember", err)
	}
	if err := d.Rejoin(); !errors.Is(err, ErrNotMember) {
		t.Errorf("rejoining no fortress = %v, want ErrNotMember", err)
	}
	if err := d.Enter(w); err != nil {
		t.Fatal(err)
	}
	if err := d.StepOut(); err != nil {
		t.Fatal(err)
	}
	if s := d.State(); !s.Joined || !s.SteppedOut || s.Device != "Tower" || len(s.Members) != 0 {
		t.Errorf("state after stepping out = %+v", s)
	}
	if _, err := os.Stat(filepath.Join(dir, "fortress.json")); err != nil {
		t.Errorf("stepping out lost the membership: %v", err)
	}

	again := &Door{Dir: dir, App: shiplog, Device: "Other", Relay: "off"}
	t.Cleanup(func() { _ = again.Close() })
	if err := again.Open(); err != nil {
		t.Fatalf("a restart while out = %v", err)
	}
	if s := again.State(); !s.Joined || !s.SteppedOut || s.Device != "Tower" {
		t.Errorf("after a restart = %+v", s)
	}
	if _, err := again.Act(t.Context(), "x", "a.b", nil); !errors.Is(err, ErrNotMember) {
		t.Errorf("an action while out = %v, want ErrNotMember", err)
	}
	if err := again.Rejoin(); err != nil {
		t.Fatal(err)
	}
	if s := again.State(); !s.Joined || s.SteppedOut || s.Device != "Tower" {
		t.Errorf("after rejoining = %+v", s)
	}
	if err := again.Rejoin(); err != nil {
		t.Errorf("rejoining while in = %v", err)
	}
}

func TestShipLogLeavesForGoodWhileSteppedOut(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fortress")
	_, w, err := phrase.New()
	if err != nil {
		t.Fatal(err)
	}
	d := &Door{Dir: dir, App: shiplog, Device: "Tower", Relay: "off"}
	t.Cleanup(func() { _ = d.Close() })
	if err := d.Enter(w); err != nil {
		t.Fatal(err)
	}
	if err := d.StepOut(); err != nil {
		t.Fatal(err)
	}
	if err := d.Leave(); err != nil {
		t.Fatal(err)
	}
	if s := d.State(); s.Joined || s.SteppedOut {
		t.Errorf("state after leaving = %+v", s)
	}
	if _, err := os.Stat(filepath.Join(dir, "fortress.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ShipLog kept its membership after leaving: %v", err)
	}
}
