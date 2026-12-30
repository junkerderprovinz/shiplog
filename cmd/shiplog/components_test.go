package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// The plugin page lists what writeComponents prints in its Components card.
func TestTheComponentsNameTheEngineAndTheLibrariesTheBuildCarries(t *testing.T) {
	var out bytes.Buffer
	if err := writeComponents(&out); err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Name       string `json:"name"`
		Version    string `json:"version"`
		RepoURL    string `json:"repoUrl"`
		LicenseURL string `json:"licenseUrl"`
	}
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	if len(rows) == 0 || rows[0].Name != "Engine" || rows[0].Version != version || rows[0].RepoURL != "https://github.com/junkerderprovinz/shiplog" {
		t.Fatalf("first row of %v, want the engine with its own version", rows)
	}
	var names []string
	for _, r := range rows[1:] {
		names = append(names, r.Name)
		if !strings.HasPrefix(r.Version, "v") || !strings.HasPrefix(r.RepoURL, "https://") || !strings.HasPrefix(r.LicenseURL, "https://") {
			t.Errorf("%s: version %q, repo %q, licence %q", r.Name, r.Version, r.RepoURL, r.LicenseURL)
		}
	}
	if got := strings.Join(names, " "); got != "Yggdrasil age" {
		t.Errorf("components = %q, want Yggdrasil age", got)
	}
}
