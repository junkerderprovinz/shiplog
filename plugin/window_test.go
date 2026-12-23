// Package plugin holds checks on the Unraid plugin's page sources.
package plugin

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/junkerderprovinz/shiplog/internal/model"
)

var pluginDir = filepath.Join("src", "shiplog", "usr", "local", "emhttp", "plugins", "shiplog")

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(pluginDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestWindowFootButtonsAreFilled keeps Close and every other answer in a
// window's foot filled (GlimStone rules 3 and 15), since without a ground of
// its own a button there reads as a word.
func TestWindowFootButtonsAreFilled(t *testing.T) {
	page := read(t, "shiplog.page")
	feet := regexp.MustCompile(`<div class="sl-win-act">(.*?)</div>`).FindAllStringSubmatch(page, -1)
	if len(feet) == 0 {
		t.Fatal("no window foot found in shiplog.page")
	}
	button := regexp.MustCompile(`<(button|a)\b[^>]*>`)
	for _, foot := range feet {
		for _, tag := range button.FindAllString(foot[1], -1) {
			if !strings.Contains(tag, "sl-win-btn") {
				t.Errorf("window foot button without sl-win-btn: %s", tag)
			}
		}
	}

	css := regexp.MustCompile(`/\*[\s\S]*?\*/`).ReplaceAllString(read(t, filepath.Join("styles", "settings.css")), "")
	rule := regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	ground := regexp.MustCompile(`(?:^|;)\s*background(?:-color)?\s*:\s*([^;]+)`)
	clear := regexp.MustCompile(`^(transparent|none)\b`)
	filled := false
	for _, m := range rule.FindAllStringSubmatch(css, -1) {
		if !strings.Contains(m[1], "sl-win-btn") {
			continue
		}
		for _, d := range ground.FindAllStringSubmatch(m[2], -1) {
			v := strings.TrimSpace(d[1])
			if clear.MatchString(v) {
				t.Errorf("%s clears the window button's fill", strings.TrimSpace(m[1]))
			} else if strings.Contains(m[1], "tt-popups-on") && !strings.Contains(m[1], ":hover") {
				filled = true
			}
		}
	}
	if !filled {
		t.Error("settings.css gives sl-win-btn no fill of its own under TowerTorch")
	}
}

// TestEveryLanguageExplainsTheBackupBeforeAnUpdate keeps the backup and
// rollback texts of the Docker tab in every language, and its English fallback
// equal to en.json.
func TestEveryLanguageExplainsTheBackupBeforeAnUpdate(t *testing.T) {
	keys := []string{"wobLabel", "wobHintOn", "wobHintOff", "heldTitle", "heldNote", "rolledTitle", "rolledNote", "rolledUnpin", "guardHint"}
	js := read(t, filepath.Join("scripts", "docker.js"))
	files, err := filepath.Glob(filepath.Join(pluginDir, "lang", "*.json"))
	if err != nil || len(files) < 26 {
		t.Fatalf("lang files = %d, %v", len(files), err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, k := range keys {
			v := texts["d_"+k]
			switch {
			case v == "":
				t.Errorf("%s lacks d_%s", filepath.Base(f), k)
			case strings.HasSuffix(k, "Note") && !strings.Contains(v, "%s"):
				t.Errorf("%s: d_%s drops the reason (%%s): %q", filepath.Base(f), k, v)
			case filepath.Base(f) == "en.json":
				want, _ := json.Marshal(v)
				if !strings.Contains(js, k+": "+string(want)) {
					t.Errorf("docker.js falls back to another English d_%s than en.json's %s", k, want)
				}
			}
		}
	}
}

// TestUpdateAllAsksOnItsOwnButton follows GlimStone's ConfirmButton: with the
// confirmation on, the first press turns the button red and asks, a bar drains
// across it while it waits, and only a second press updates.
func TestUpdateAllAsksOnItsOwnButton(t *testing.T) {
	js := read(t, filepath.Join("scripts", "docker.js"))
	if strings.Contains(js, "window.confirm") || strings.Contains(js, "confirmAll") {
		t.Error("Update all still opens a browser dialog to confirm")
	}
	for _, want := range []string{`btn.classList.contains("sl-armed")`, `btn.classList.add("sl-armed")`, `T("askAll").replace("%n", n)`, "ARMED_MS = 4000"} {
		if !strings.Contains(js, want) {
			t.Errorf("docker.js lacks %s", want)
		}
	}
	css := read(t, filepath.Join("styles", "docker.css"))
	if !regexp.MustCompile(`a\.sl-updall\.sl-armed \{[^}]*background-color: var\(--tt-err`).MatchString(css) {
		t.Error("the asking button does not turn red")
	}
	if !regexp.MustCompile(`(?s)prefers-reduced-motion: no-preference\).*a\.sl-updall\.sl-armed \{[^}]*animation: sl-updall-drain 4000ms linear forwards`).MatchString(css) {
		t.Error("no bar drains across the asking button")
	}
	files, err := filepath.Glob(filepath.Join(pluginDir, "lang", "*.json"))
	if err != nil || len(files) < 26 {
		t.Fatalf("lang files = %d, %v", len(files), err)
	}
	for _, f := range files {
		var texts map[string]any
		if err := json.Unmarshal([]byte(read(t, filepath.Join("lang", filepath.Base(f)))), &texts); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		ask, _ := texts["d_askAll"].(string)
		if !strings.Contains(ask, "%n") {
			t.Errorf("%s: d_askAll = %q, want the count", filepath.Base(f), ask)
		}
		if _, ok := texts["d_confirmAll"]; ok {
			t.Errorf("%s still carries d_confirmAll", filepath.Base(f))
		}
		if filepath.Base(f) == "en.json" {
			want, _ := json.Marshal(ask)
			if !strings.Contains(js, "askAll: "+string(want)) {
				t.Errorf("docker.js falls back to another English d_askAll than en.json's %s", want)
			}
		}
	}
}

// TestEveryLanguageCountsKnownVulnerabilities keeps the texts of the
// vulnerability check in every language with their counts, and the Docker
// tab's English fallback equal to en.json.
func TestEveryLanguageCountsKnownVulnerabilities(t *testing.T) {
	counts := map[string][]string{
		"vulnTitle": nil, "vulnBadgeHint": nil, "vulnAnd": nil,
		"vulnCrit_one": {"%n"}, "vulnCrit_other": {"%n"}, "vulnHigh_one": {"%n"}, "vulnHigh_other": {"%n"},
		"vulnRunning": {"%v"}, "vulnInstalled": {"%v"}, "vulnNone": nil, "vulnNoneInstalled": nil,
		"vulnCloses": {"%v"}, "vulnClosesNone": nil, "vulnNewestUnknown": nil, "vulnRaised": {"%v"},
		"vulnSystem": nil, "vulnNoPackages": nil, "vulnFailed": nil, "vulnFixed": nil, "vulnMore": {"%n"},
		"vulnChecked": {"%t", "%i"}, "vulnNoUpdate": nil, "unraidStale": {"%d"},
		"vulnWithFix": {"%v"}, "vulnNoFix": {"%v"}, "vulnBoth": {"%f", "%u"}, "vulnNoFixCount": {"%n"}, "vulnNoFixTag": nil,
	}
	js := read(t, filepath.Join("scripts", "docker.js"))
	page := read(t, "shiplog.page")
	files, err := filepath.Glob(filepath.Join(pluginDir, "lang", "*.json"))
	if err != nil || len(files) < 26 {
		t.Fatalf("lang files = %d, %v", len(files), err)
	}
	for _, k := range []string{"s_vulns", "s_vulns_sub", "s_vuln_check", "s_vuln_check_desc"} {
		if !strings.Contains(page, "$L['"+k+"']") {
			t.Errorf("shiplog.page does not show %s", k)
		}
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, k := range []string{"s_vulns", "s_vulns_sub", "s_vuln_check", "s_vuln_check_desc"} {
			if texts[k] == "" {
				t.Errorf("%s lacks %s", filepath.Base(f), k)
			}
		}
		if !strings.Contains(texts["s_vuln_check_desc"], "api.osv.dev") {
			t.Errorf("%s: s_vuln_check_desc does not say where the package names go", filepath.Base(f))
		}
		for k, want := range counts {
			v := texts["d_"+k]
			if v == "" {
				t.Errorf("%s lacks d_%s", filepath.Base(f), k)
				continue
			}
			for _, ph := range want {
				if !strings.Contains(v, ph) {
					t.Errorf("%s: d_%s drops %s: %q", filepath.Base(f), k, ph, v)
				}
			}
			if filepath.Base(f) == "en.json" {
				quoted, _ := json.Marshal(v)
				if !strings.Contains(js, k+": "+string(quoted)) {
					t.Errorf("docker.js falls back to another English d_%s than en.json's %s", k, quoted)
				}
			}
		}
	}
}

// TestEveryLanguageGivesTheRiskReasons keeps a text for every reason the
// engine sends as a code, with its values, and the English one equal to the
// engine's own.
func TestEveryLanguageGivesTheRiskReasons(t *testing.T) {
	js := read(t, filepath.Join("scripts", "docker.js"))
	files, err := filepath.Glob(filepath.Join(pluginDir, "lang", "*.json"))
	if err != nil || len(files) < 26 {
		t.Fatalf("lang files = %d, %v", len(files), err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for code, en := range model.ReasonCodes {
			v := texts["d_reason_"+code]
			if v == "" {
				t.Errorf("%s lacks d_reason_%s", filepath.Base(f), code)
				continue
			}
			for _, ph := range []string{"%1", "%2"} {
				if strings.Contains(en, ph) != strings.Contains(v, ph) {
					t.Errorf("%s: d_reason_%s and English differ in %s: %q", filepath.Base(f), code, ph, v)
				}
			}
			if filepath.Base(f) == "en.json" {
				if v != en {
					t.Errorf("en.json d_reason_%s = %q, the engine says %q", code, v, en)
				}
				quoted, _ := json.Marshal(v)
				if !strings.Contains(js, "reason_"+code+": "+string(quoted)) {
					t.Errorf("docker.js falls back to another English reason_%s than en.json's %s", code, quoted)
				}
			}
		}
	}
	if !strings.Contains(js, "riskReason(st)") {
		t.Error("the window does not say the reason from its code")
	}
}

// TestStylesCarryNoControlCharacters keeps escapes such as \25B8 in the CSS
// as text, since a control character in their place shows as stray letters.
func TestStylesCarryNoControlCharacters(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(pluginDir, "styles", "*.css"))
	if err != nil || len(files) == 0 {
		t.Fatalf("css files = %v, %v", files, err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, b := range raw {
			if b < 0x20 && b != '\n' && b != '\t' && b != '\r' {
				t.Errorf("%s: control character 0x%02x at byte %d", filepath.Base(f), b, i)
			}
		}
	}
}

// TestTheWindowHeaderShowsTheWholeReason keeps the risk reason in full on a
// line of its own under the title, without a marquee and without cutting it.
func TestTheWindowHeaderShowsTheWholeReason(t *testing.T) {
	js := read(t, filepath.Join("scripts", "docker.js"))
	css := read(t, filepath.Join("styles", "docker.css"))
	for _, gone := range []string{"armJumpMarquee", "sl-jump-marquee", "sl-jump-scroll"} {
		if strings.Contains(js, gone) || strings.Contains(css, gone) {
			t.Errorf("the header still scrolls through %s", gone)
		}
	}
	rule := regexp.MustCompile(`\.sl-bubble \.sl-jump\{([^}]*)\}`).FindStringSubmatch(css)
	if rule == nil {
		t.Fatal("docker.css has no rule for the reason")
	}
	for _, want := range []string{"flex:1 0 100%", "white-space:normal", "order:9"} {
		if !strings.Contains(rule[1], want) {
			t.Errorf("the reason's rule lacks %s: %s", want, rule[1])
		}
	}
	if strings.Contains(rule[1], "ellipsis") || strings.Contains(rule[1], "nowrap") {
		t.Errorf("the reason is still cut short: %s", rule[1])
	}
	if !regexp.MustCompile(`\.sl-bubble \.sl-bh\{[^}]*flex-wrap:wrap`).MatchString(css) {
		t.Error("the header row does not wrap the reason onto its own line")
	}
}

// TestTheWindowHeaderHoldsTheSwitchesAndTheTemplateButtons keeps the
// auto-update switches and the template's buttons in the header, the buttons
// next to the repository, and the close button in the corner when they wrap.
func TestTheWindowHeaderHoldsTheSwitchesAndTheTemplateButtons(t *testing.T) {
	js := read(t, filepath.Join("scripts", "docker.js"))
	header := regexp.MustCompile(`(?s)<div class="sl-bh">.*?</div>`).FindString(js)
	if header == "" {
		t.Fatal("docker.js has no window header")
	}
	for _, want := range []string{"${autoHTML(st)}", "${tpl}${gh}"} {
		if !strings.Contains(header, want) {
			t.Errorf("the window header lacks %s", want)
		}
	}
	css := read(t, filepath.Join("styles", "docker.css"))
	for name, rule := range map[string]string{
		"the buttons do not wrap":           `\.sl-bubble \.sl-bh-right\{[^}]*flex-wrap:wrap`,
		"the switch does not sit right":     `\.sl-bubble \.sl-bh\{[^}]*justify-content:flex-end`,
		"the version leaves the left edge":  `\.sl-bubble \.sl-bh-left\{[^}]*margin-right:auto`,
		"the close button leaves its place": `\.sl-bubble \.sl-bh \.sl-x\{[^}]*position:absolute`,
	} {
		if !regexp.MustCompile(rule).MatchString(css) {
			t.Error(name)
		}
	}
	for _, script := range []string{"docker.js", "plugins.js"} {
		if !strings.Contains(read(t, filepath.Join("scripts", script)), `<span class="sl-bh-left"><span class="sl-ver">`) {
			t.Errorf("%s does not keep the version and its pills together on the left", script)
		}
	}
	page := read(t, "shiplog.Docker.page")
	for _, glyph := range []string{"FileText", "Clock"} {
		if !strings.Contains(page, "'"+glyph+"' => $slG['"+glyph+"']") {
			t.Errorf("shiplog.Docker.page does not hand docker.js the glyph %s", glyph)
		}
	}
}

// TestACardWithoutABadgeCentresItsText keeps a note or section that has no
// badge on the card's top edge from keeping the room that badge would need,
// and spaced like the other cards.
func TestACardWithoutABadgeCentresItsText(t *testing.T) {
	css := read(t, filepath.Join("styles", "docker.css"))
	rule := regexp.MustCompile(`html\.tt-popups-on \.sl-bubble :is\(\.sl-sec,\.sl-unmaint-note\):not\(:has\(> h4, > summary > h4\)\)\{([^}]*)\}`).FindStringSubmatch(css)
	if rule == nil {
		t.Fatal("docker.css has no rule for a card without a badge")
	}
	if !strings.Contains(rule[1], "padding:12px 14px") || !strings.Contains(rule[1], "margin-top:10px") {
		t.Errorf("a card without a badge = %s", rule[1])
	}
}

// TestAnImageWithoutAFixSaysWhatToDo keeps the hint for vulnerabilities no
// update closes to a window without an update, and the check's time and
// image on every list.
func TestAnImageWithoutAFixSaysWhatToDo(t *testing.T) {
	js := read(t, filepath.Join("scripts", "docker.js"))
	for _, want := range []string{`!isUpdate(st) ? T("vulnNoUpdate")`, `T("vulnChecked")`} {
		if !strings.Contains(js, want) {
			t.Errorf("docker.js lacks %s", want)
		}
	}
}

// TestTheWindowIsAModalDialog keeps the window announced as a modal dialog, so
// screen readers and overlays leave the page behind its backdrop alone.
func TestTheWindowIsAModalDialog(t *testing.T) {
	js := read(t, filepath.Join("scripts", "docker.js"))
	for _, want := range []string{`b.setAttribute("role", "dialog")`, `b.setAttribute("aria-modal", "true")`} {
		if !strings.Contains(js, want) {
			t.Errorf("docker.js lacks %s", want)
		}
	}
}

// TestOnlyTheFixableVulnerabilitiesColourTheChip keeps the chip's colour on
// the ones with a fix available, the ones without dimmed beside them, and a
// chip with nothing to fix neutral, all from TowerTorch's state tokens.
func TestOnlyTheFixableVulnerabilitiesColourTheChip(t *testing.T) {
	js := read(t, filepath.Join("scripts", "docker.js"))
	for _, want := range []string{
		`(v.critical || 0) - (v.no_fix_critical || 0)`,
		`(fc ? " sl-vuln-crit" : fh ? "" : " sl-vuln-quiet")`,
		`<span class="sl-vuln-nofix">`,
		`T("vulnNoFixTag")`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("docker.js lacks %s", want)
		}
	}
	css := read(t, filepath.Join("styles", "docker.css"))
	for _, want := range []string{
		`.sl-autoff.sl-vuln .sl-vuln-nofix{opacity:.6}`,
		`html.tt-popups-on .sl-autoff.sl-vuln{color:var(--tt-warn-ink,#d08a1c);background:color-mix(in srgb,var(--tt-warn,#d08a1c) 18%,transparent)}`,
		`html.tt-popups-on .sl-autoff.sl-vuln.sl-vuln-crit{color:var(--tt-err-ink,#d9534f);background:color-mix(in srgb,var(--tt-err,#d9534f) 18%,transparent)}`,
		`.sl-autoff.sl-vuln.sl-vuln-quiet{`,
		`html.tt-popups-on .sl-autoff.sl-vuln.sl-vuln-quiet{`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("docker.css lacks %s", want)
		}
	}
}

// TestLinkChipsAreNotUnderlined keeps Unraid's underline on a hovered or
// focused link, whose a:hover outranks a single class, off ShipLog's chips and
// buttons.
func TestLinkChipsAreNotUnderlined(t *testing.T) {
	css := regexp.MustCompile(`/\*[\s\S]*?\*/`).ReplaceAllString(read(t, filepath.Join("styles", "docker.css")), "")
	var sel string
	for _, m := range regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`).FindAllStringSubmatch(css, -1) {
		if strings.Contains(m[2], "text-decoration:none") && strings.Contains(m[1], ":hover") && strings.Contains(m[1], ":focus-visible") {
			sel = m[1]
		}
	}
	if sel == "" {
		t.Fatal("docker.css has no rule that keeps a hovered or focused link plain")
	}
	for _, cls := range []string{".sl-chip", ".sl-autoff", ".sl-updall", ".sl-bubble .sl-gh", ".sl-bubble .sl-upd", ".sl-bubble .sl-relx"} {
		if !strings.Contains(sel, cls) {
			t.Errorf("%s still takes Unraid's underline on hover", cls)
		}
	}
	if !strings.HasPrefix(strings.TrimSpace(sel), ":is(") {
		t.Errorf("the rule %q is not lifted above Unraid's a:hover", sel)
	}
}

// TestTheVulnerabilityListStaysFolded keeps the window's list of
// vulnerabilities behind its counts line, so the release notes stay in view,
// and says how many the list leaves out.
func TestTheVulnerabilityListStaysFolded(t *testing.T) {
	js := read(t, filepath.Join("scripts", "docker.js"))
	for _, want := range []string{`<details class="sl-sec sl-vulns"><summary>`, `T("vulnMore")`, `vulnCount(st) - list.length`} {
		if !strings.Contains(js, want) {
			t.Errorf("docker.js lacks %s", want)
		}
	}
	if strings.Contains(js, "<details open") {
		t.Error("the vulnerability list opens by itself")
	}
}

// TestTheVulnerabilityCheckIsOnUntilSwitchedOff keeps the settings page and
// the start script on the engine's default.
func TestTheVulnerabilityCheckIsOnUntilSwitchedOff(t *testing.T) {
	if page := read(t, "shiplog.page"); !strings.Contains(page, `$vulnCheck = (!isset($cfg['VULN_CHECK']) || $cfg['VULN_CHECK'] !== 'false');`) {
		t.Error("shiplog.page does not show the check on without a saved setting")
	}
	if rc := read(t, filepath.Join("scripts", "rc.shiplog")); !strings.Contains(rc, "\nVULN_CHECK=\"true\"\n") {
		t.Error("rc.shiplog does not start the engine with the check on")
	}
	var en map[string]string
	if err := json.Unmarshal([]byte(read(t, filepath.Join("lang", "en.json"))), &en); err != nil {
		t.Fatal(err)
	}
	if d := en["s_vuln_check_desc"]; !strings.HasPrefix(d, "On by default.") || !strings.Contains(d, "Turning it off saves") {
		t.Errorf("s_vuln_check_desc = %q, want it on by default and what switching it off saves", d)
	}
}

// TestBubbleNamesOnlyAVouchedVersion keeps the window's "running → next" header
// to tags the engine could prove. A rolling tag's newest changelog entry says
// nothing about the image it serves.
func TestBubbleNamesOnlyAVouchedVersion(t *testing.T) {
	js := read(t, filepath.Join("scripts", "docker.js"))
	m := regexp.MustCompile(`(?s)const next = (.*?);`).FindStringSubmatch(js[strings.Index(js, "function bubbleHTML"):])
	if m == nil {
		t.Fatal("no next version in bubbleHTML")
	}
	if strings.Contains(m[1], "newestRel") || strings.Contains(m[1], "entries") {
		t.Errorf("the next version reads a changelog entry: %s", m[1])
	}
}

func TestTheContainerWindowNamesANewerTemplate(t *testing.T) {
	page := read(t, "shiplog.Docker.page")
	modAt := strings.Index(page, `<script defer src="<?autov('/plugins/shiplog/scripts/template-drift.js')?>"></script>`)
	if modAt < 0 || modAt > strings.Index(page, "scripts/docker.js") {
		t.Error("shiplog.Docker.page does not load template-drift.js before docker.js")
	}
	js := read(t, filepath.Join("scripts", "docker.js"))
	for _, want := range []string{"window.ShipLogTemplateDrift.html(st.template, T, hintHTML(st))", "wireHint(b, st);", "window.ShipLogTemplateDrift.buttons(st.template, T, ghLink)", "if (st.template_new) row.appendChild(templateBadge(st))"} {
		if !strings.Contains(js, want) {
			t.Errorf("docker.js lacks %s", want)
		}
	}
	files, err := filepath.Glob(filepath.Join(pluginDir, "lang", "*.json"))
	if err != nil || len(files) < 26 {
		t.Fatalf("lang files = %d, %v", len(files), err)
	}
	for _, f := range files {
		var texts map[string]any
		if err := json.Unmarshal([]byte(read(t, filepath.Join("lang", filepath.Base(f)))), &texts); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, k := range []string{"tplTitle", "tplLead", "tplMine", "tplCa", "tplMissing", "tplEqual", "tplSame", "tplNone", "tplNewer", "tplNewerHint", "tplHide", "tplHideHint", "tplShow", "tplShowHint", "tpl", "tplView", "tplHistory"} {
			v, _ := texts["d_"+k].(string)
			if strings.TrimSpace(v) == "" {
				t.Errorf("%s lacks d_%s", filepath.Base(f), k)
				continue
			}
			if filepath.Base(f) == "en.json" {
				quoted, _ := json.Marshal(v)
				if !strings.Contains(js, k+": "+string(quoted)) {
					t.Errorf("docker.js falls back to another English %s than en.json's %s", k, quoted)
				}
			}
		}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node is not installed")
		}
		t.Skip("node is not installed")
	}
	if out, err := exec.Command(node, "--test", filepath.Join("test", "template-drift.test.js")).CombinedOutput(); err != nil {
		t.Fatalf("node --test: %v\n%s", err, out)
	}
}

func TestTheAutoUpdatePillIsToldApartFromTheOtherPills(t *testing.T) {
	js := read(t, filepath.Join("scripts", "docker.js"))
	if !strings.Contains(js, `el("a", "sl-autoff sl-noauto", `) || !strings.Contains(js, `row.querySelector(":scope > .sl-noauto")`) {
		t.Error("switching auto-update can take another pill for its own")
	}
}

func TestTheContainerWindowKeepsOnlyADraggedSize(t *testing.T) {
	page := read(t, "shiplog.Docker.page")
	modAt := strings.Index(page, `<script defer src="<?autov('/plugins/shiplog/scripts/window-size.js')?>"></script>`)
	if modAt < 0 || modAt > strings.Index(page, "scripts/docker.js") {
		t.Error("shiplog.Docker.page does not load window-size.js before docker.js")
	}
	if !strings.Contains(read(t, filepath.Join("scripts", "docker.js")), "window.ShipLogWindowSize.hold(b, localStorage, ResizeObserver)") {
		t.Error("docker.js does not hold the window's size")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node is not installed")
		}
		t.Skip("node is not installed")
	}
	if out, err := exec.Command(node, "--test", filepath.Join("test", "window-size.test.js")).CombinedOutput(); err != nil {
		t.Fatalf("node --test: %v\n%s", err, out)
	}
}

// TestTheTokenGuideIsLinkedWhereATokenHelps ties the README's section to the
// note about GitHub's rate limit and to the token's field in the settings.
func TestTheTokenGuideIsLinkedWhereATokenHelps(t *testing.T) {
	readme, err := os.ReadFile(filepath.Join("..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "\n### GitHub token\n") {
		t.Error("README.md lacks the section #github-token points at")
	}
	const guide = "https://github.com/junkerderprovinz/shiplog#github-token"
	js := read(t, filepath.Join("scripts", "docker.js"))
	if !strings.Contains(js, `ghLink("`+guide+`", T("tokenGuide"))`) {
		t.Error("the rate limit note in docker.js does not link the guide")
	}
	if !strings.Contains(read(t, "shiplog.page"), `$slLink('`+guide+`', $L['d_tokenGuide'])`) {
		t.Error("the GitHub token's row in shiplog.page does not link the guide")
	}
	files, err := filepath.Glob(filepath.Join(pluginDir, "lang", "*.json"))
	if err != nil || len(files) < 26 {
		t.Fatalf("lang files = %d, %v", len(files), err)
	}
	for _, f := range files {
		var texts map[string]any
		if err := json.Unmarshal([]byte(read(t, filepath.Join("lang", filepath.Base(f)))), &texts); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if v, _ := texts["d_tokenGuide"].(string); strings.TrimSpace(v) == "" {
			t.Errorf("%s lacks d_tokenGuide", filepath.Base(f))
		}
	}
}
