package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/shiplog/internal/config"
)

func TestOnlyTheTokensInUseAreWatched(t *testing.T) {
	key := filepath.Join(t.TempDir(), "openrouter.key")
	if err := os.WriteFile(key, []byte("sk-or-v1-abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		cfg  config.Config
		want map[string]string
	}{
		"nothing set": {config.Config{}, map[string]string{"github": "", "dockerhub": "", "openrouter": ""}},
		"all set": {
			config.Config{GithubToken: "gh", DockerHubUser: "alice", DockerHubToken: "dh", AIProvider: "openrouter", OpenRouterKeyFile: key},
			map[string]string{"github": "gh", "dockerhub": "alice:dh", "openrouter": "sk-or-v1-abc"},
		},
		"local summaries, no Docker Hub user": {
			config.Config{DockerHubToken: "dh", AIProvider: "local", OpenRouterKeyFile: key},
			map[string]string{"github": "", "dockerhub": "", "openrouter": ""},
		},
	} {
		for _, tok := range tokenList(tc.cfg) {
			if got := tok.Secret(); got != tc.want[tok.ID] {
				t.Errorf("%s: %s = %q, want %q", name, tok.ID, got, tc.want[tok.ID])
			}
		}
	}
}
