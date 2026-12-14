package plugin

import (
	"regexp"
	"strings"
	"testing"
)

// TestAVerdictButtonIsAWashOfItsState follows GlimStone 5's state buttons: the
// state's hue as a wash under its own ink, a stronger wash under the pointer,
// and no solid fill.
func TestAVerdictButtonIsAWashOfItsState(t *testing.T) {
	css := read(t, "styles/settings.css")
	for _, s := range []string{"ok", "err"} {
		for _, want := range []string{
			"html.tt-popups-on #sl-cfg .sl-btn.sl-" + s + " { background: color-mix(in srgb, var(--tt-" + s + ") 17%, transparent) !important; color: var(--sl-" + s + ") !important; }",
			"html.tt-popups-on #sl-cfg .sl-btn.sl-" + s + ":hover { background: color-mix(in srgb, var(--tt-" + s + ") 26%, transparent) !important; }",
		} {
			if !strings.Contains(css, want) {
				t.Errorf("settings.css is missing %q", want)
			}
		}
	}
	if strings.Contains(css, "--tt-ok-fg") || strings.Contains(css, "--tt-err-fg") {
		t.Error("a verdict still sets its words on a solid fill")
	}
}

// TestADisabledButtonKeepsAFaintWash follows GlimStone 5: a disabled control
// keeps a faint wash with its words at 38% of the text colour, where fading the
// whole button would let the ground show through it.
func TestADisabledButtonKeepsAFaintWash(t *testing.T) {
	css := read(t, "styles/settings.css")
	layer := css[strings.Index(css, "@layer shiplog-settings"):]
	for _, want := range []string{
		"html.tt-popups-on #sl-cfg .sl-btn:disabled { opacity: 1 !important; background: rgb(255 255 255 / .06) !important; box-shadow: none !important; color: color-mix(in oklab, var(--tt-text, #e6e6e6) 38%, transparent) !important; cursor: not-allowed !important; }",
		"html.tt-popups-on:is(.Theme--white, .Theme--azure) #sl-cfg .sl-btn:disabled { background: rgb(0 0 0 / .05) !important; }",
		"html.tt-popups-on #sl-cfg .sl-btn:disabled .sl-g { color: inherit !important; }",
	} {
		if !strings.Contains(layer, want) {
			t.Errorf("the settings layer is missing %q", want)
		}
	}
}

// TestTheSwitchesMoveOnTheMotionTokens keeps every switch the page draws itself
// on TowerTorch's motion tokens, so its levels and reduced motion reach them.
func TestTheSwitchesMoveOnTheMotionTokens(t *testing.T) {
	own := regexp.MustCompile(`transition: (background-color|left) \.\d+s`)
	for _, f := range []string{"styles/settings.css", "styles/notify-card.css"} {
		css := read(t, f)
		if m := own.FindString(css); m != "" {
			t.Errorf("%s: a switch keeps a time of its own: %q", f, m)
		}
		for _, want := range []string{
			"transition: background-color var(--tt-motion-control-dur, 120ms)",
			"transition: left var(--tt-motion-control-dur, 150ms)",
		} {
			if !strings.Contains(css, want) {
				t.Errorf("%s is missing %q", f, want)
			}
		}
	}
}

// TestEveryPillOfAStateWearsItsWashAndInk follows GlimStone 5's badges under
// TowerTorch: a pill of one state is a wash of its hue under the hue's own ink
// without a dot, the problem states included, and its colours come from
// TowerTorch's tokens.
func TestEveryPillOfAStateWearsItsWashAndInk(t *testing.T) {
	css := read(t, "styles/docker.css")
	for cls, tone := range map[string]string{
		"low": "ok", "ok": "ok", "mid": "warn", "high": "err", "crit": "err", "unmaint": "err", "dep": "warn",
	} {
		want := "html.tt-popups-on .sl-pill.sl-" + cls + "{color:var(--tt-" + tone + "-ink);background:color-mix(in srgb,var(--tt-" + tone + ") 17%,transparent)}"
		if !strings.Contains(css, want) {
			t.Errorf("docker.css is missing %q", want)
		}
	}
	for _, want := range []string{
		"html.tt-popups-on .sl-pill .sl-dot{display:none}",
		"html.tt-popups-on .sl-pill.sl-grey{color:var(--tt-text-dim);background:color-mix(in srgb,var(--tt-text-dim) 17%,transparent)}",
		"html.tt-popups-on .sl-pill.sl-info{color:var(--tt-info);background:color-mix(in srgb,var(--tt-info) 17%,transparent)}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("docker.css is missing %q", want)
		}
	}
	if regexp.MustCompile(`html\.tt-popups-on \.sl-pill[^{]*\{[^}]*background:#`).MatchString(css) {
		t.Error("a pill under TowerTorch still has a solid fill")
	}
}

// TestAProblemMarkInTheListIsAWash keeps the unmaintained and demoted markers
// on a Docker row in the same wash and ink as their pills under TowerTorch.
func TestAProblemMarkInTheListIsAWash(t *testing.T) {
	css := read(t, "styles/docker.css")
	for cls, tone := range map[string]string{"unmaint": "err", "dep": "warn"} {
		for _, want := range []string{
			"html.tt-popups-on .sl-chip.sl-" + cls + "{color:var(--tt-" + tone + "-ink);background:color-mix(in srgb,var(--tt-" + tone + ") 17%,transparent)}",
			"html.tt-popups-on .sl-chip.sl-" + cls + ":hover{color:var(--tt-" + tone + "-ink);background:color-mix(in srgb,var(--tt-" + tone + ") 26%,transparent)}",
		} {
			if !strings.Contains(css, want) {
				t.Errorf("docker.css is missing %q", want)
			}
		}
	}
}

// TestAHintInACardIsANotice follows GlimStone's notice under TowerTorch: a hint
// inside a card takes the card's radius and the soft wash of its state, and its
// words keep the text colour.
func TestAHintInACardIsANotice(t *testing.T) {
	css := read(t, "styles/settings.css")
	for _, want := range []string{
		"html.tt-popups-on .sl-cfg :is(.sl-warn, .sl-hubnote, .sl-notice) { padding: 12px 16px; border-radius: var(--sl-r-card); color: var(--tt-text, #e6e6e6);",
		"html.tt-popups-on .sl-cfg .sl-warn { background: color-mix(in srgb, var(--tt-warn, #ff832b) 6%, transparent); }",
		"html.tt-popups-on .sl-cfg :is(.sl-hubnote, .sl-notice) { background: rgb(255 255 255 / .05); }",
		"html.tt-popups-on .sl-cfg .sl-warn .sl-g { color: var(--sl-warn); }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("settings.css is missing %q", want)
		}
	}
}
