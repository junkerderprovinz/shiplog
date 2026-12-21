package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheCryptoWindowAsksForACurrency(t *testing.T) {
	page, err := os.ReadFile(filepath.Join(pluginDir, "shiplog.page"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "'s_give_appeal_crypto'") {
		t.Error("the crypto window does not take its own appeal")
	}
	files, _ := filepath.Glob(filepath.Join(pluginDir, "lang", "*.json"))
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if a, c := texts["s_give_appeal"], texts["s_give_appeal_crypto"]; a == "" || c == "" || a == c {
			t.Errorf("%s: appeal %q, crypto appeal %q", filepath.Base(f), a, c)
		}
	}
}
