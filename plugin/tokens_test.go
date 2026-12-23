package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEveryLanguageNamesTheTokenStates(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(pluginDir, "lang", "*.json"))
	if err != nil || len(files) < 26 {
		t.Fatalf("lang files = %d, %v", len(files), err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(b, &texts); err != nil {
			t.Fatalf("%s: %v", filepath.Base(f), err)
		}
		for k, holes := range map[string]int{"s_tok_valid": 0, "s_tok_until": 1, "s_tok_soon": 1, "s_tok_rejected": 0, "s_tok_unknown": 0} {
			if texts[k] == "" || strings.Count(texts[k], "%s") != holes {
				t.Errorf("%s: %s = %q, want %d placeholders", filepath.Base(f), k, texts[k], holes)
			}
		}
	}
}

func TestTheSettingsShowEachTokensState(t *testing.T) {
	if !strings.Contains(read(t, filepath.Join("server", "status.php")), `'tokens' => '/api/tokens'`) {
		t.Error("status.php does not pass the token states on")
	}
	page, js := read(t, "shiplog.page"), read(t, filepath.Join("scripts", "settings.js"))
	lib, main := strings.Index(page, "autov('/plugins/shiplog/scripts/token-state.js')"), strings.Index(page, "autov('/plugins/shiplog/scripts/settings.js')")
	if lib < 0 || lib > main {
		t.Error("the page does not load token-state.js before settings.js")
	}
	for _, id := range []string{"sl-gh-result", "sl-dh-result", "sl-or-key-result"} {
		if !strings.Contains(page, `id="`+id+`"`) || !strings.Contains(js, `"`+id+`"`) {
			t.Errorf("no line for the state in %s", id)
		}
	}
}

func TestTheTokenMessagesAreOnUntilSwitchedOff(t *testing.T) {
	page := read(t, "shiplog.page")
	for _, want := range []string{
		`$notifyTokens = (!isset($cfg['NOTIFY_TOKENS']) || $cfg['NOTIFY_TOKENS'] !== 'false');`,
		`$slSwitch('sl-notify-tokens', 'NOTIFY_TOKENS', $notifyTokens)`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("shiplog.page lacks %s", want)
		}
	}
	rc := read(t, filepath.Join("scripts", "rc.shiplog"))
	for _, want := range []string{"\nNOTIFY_TOKENS=\"true\"\n", " NOTIFY_TEMPLATES NOTIFY_TOKENS "} {
		if !strings.Contains(rc, want) {
			t.Errorf("rc.shiplog lacks %q", want)
		}
	}
}
