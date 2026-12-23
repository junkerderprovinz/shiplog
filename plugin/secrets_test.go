package plugin

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestATokenIsCheckedInTheBodyOfAPost keeps the GitHub and Docker Hub tokens
// out of nginx's access log, which records every URL with its query.
func TestATokenIsCheckedInTheBodyOfAPost(t *testing.T) {
	js := read(t, filepath.Join("scripts", "settings.js"))
	if regexp.MustCompile(`[?&](token|user|secret)=`).MatchString(js) {
		t.Error("settings.js puts a token or a login in a check's URL")
	}
	if !strings.Contains(js, `engine("tokens/check", "POST", {`) {
		t.Error("settings.js does not post a token to the engine")
	}
	if !strings.Contains(read(t, filepath.Join("server", "status.php")), `'tokens/check' => ['POST']`) {
		t.Error("status.php does not pass the check on")
	}
}

// TestTheSettingsFileIsForRootAlone keeps shiplog.cfg, which holds the GitHub
// and Docker Hub tokens, readable by root only, also when an older install or
// a first save left it 0644.
func TestTheSettingsFileIsForRootAlone(t *testing.T) {
	rc := read(t, filepath.Join("scripts", "rc.shiplog"))
	fix := strings.Index(rc, `[ -f "$CFG" ] && chmod 600 "$CFG"`)
	load := strings.Index(rc, `[ -f "$CFG" ] && . "$CFG"`)
	if fix < 0 || load < 0 || fix > load {
		t.Error("rc.shiplog does not make the cfg root-only before it reads it")
	}
	page := read(t, "shiplog.page")
	if !strings.Contains(page, `@chmod('/boot/config/plugins/shiplog/shiplog.cfg', 0600);`) {
		t.Error("the settings page leaves the cfg as update.php created it")
	}
	raw, err := os.ReadFile("unraid/shiplog.plg")
	if err != nil {
		t.Fatal(err)
	}
	plg := string(raw)
	post := regexp.MustCompile(`(?s)<!-- Post-install.*?</FILE>`).FindString(plg)
	if !strings.Contains(post, `chmod 600 &plgPath;/&slug;.cfg`) {
		t.Error("an install or upgrade leaves an existing cfg readable by everyone")
	}
}

// TestUninstallTakesTheOpenRouterKey deletes the key with the plugin and
// keeps the other settings, as before.
func TestUninstallTakesTheOpenRouterKey(t *testing.T) {
	raw, err := os.ReadFile("unraid/shiplog.plg")
	if err != nil {
		t.Fatal(err)
	}
	remove := regexp.MustCompile(`(?s)<FILE Run="/bin/bash" Method="remove">(.*?)</FILE>`).FindStringSubmatch(string(raw))
	if remove == nil {
		t.Fatal("shiplog.plg has no remove script")
	}
	if !strings.Contains(remove[1], "rm -f &plgPath;/openrouter.key") {
		t.Error("uninstall leaves the OpenRouter key on the flash")
	}
	if regexp.MustCompile(`rm [^\n]*(\.cfg|notify\.json|&plgPath;/?\s|&plgPath;/\*\s)`).MatchString(remove[1]) {
		t.Error("uninstall removes more of the settings than the key")
	}
}
