//go:build unix

package plugins

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Opening a FIFO for reading waits for a writer, so a FIFO under the plugin
// directories would hold the scan forever.
func TestTheScanPassesOverAFIFO(t *testing.T) {
	h := newHost(t)
	fifo := filepath.Join(h.boot, "pipe.plg")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(fifo, filepath.Join(h.installed, "pipe.plg")); err != nil {
		t.Fatal(err)
	}
	h.install("demo.plg", plg("2026.01.01", ""))
	if err := syscall.Mkfifo(filepath.Join(h.fetched, "demo.plg"), 0o644); err != nil {
		t.Fatal(err)
	}

	done := make(chan []Plugin, 1)
	go func() {
		ps, _ := (&Scanner{Installed: h.installed, Fetched: h.fetched}).Scan()
		done <- ps
	}()
	select {
	case ps := <-done:
		if len(ps) != 1 || ps[0].File != "demo.plg" || ps[0].State != StateUnchecked || ps[0].Latest != "" {
			t.Errorf("plugins = %+v, want demo.plg alone and unchecked", ps)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the scan is still waiting on the FIFO")
	}
}
