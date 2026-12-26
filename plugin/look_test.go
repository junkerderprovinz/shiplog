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
	if regexp.MustCompile(`\.sl-(ok|err)\b[^{]*\{[^}]*--tt-(ok|err)-fg`).MatchString(css) {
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

// TestTheInfoGlyphFollowsShapeAndGlyphStyle holds the three places that draw an
// (i) to GlimStone's mark: a filled box with the letter cut out, a ring in the
// line set, and an outline that takes the control radius.
func TestTheInfoGlyphFollowsShapeAndGlyphStyle(t *testing.T) {
	for _, c := range []struct{ script, css, sel string }{
		{"shiplog.page", "styles/settings.css", ".sl-info"},
		{"scripts/notify-card.js", "styles/notify-card.css", ".glim-nc-info"},
		{"scripts/docker.js", "styles/docker.css", ".sl-bubble .sl-au-info"},
	} {
		src, css := read(t, c.script), read(t, c.css)
		if strings.Contains(src, `<circle cx="8" cy="8" r="7"`) {
			t.Errorf("%s draws the ring into its (i)", c.script)
		}
		for _, want := range []string{`<path class="glim-glyph-filled"`, `<g class="glim-glyph-line">`} {
			if !strings.Contains(src, want) {
				t.Errorf("%s: the (i) is missing %q", c.script, want)
			}
		}
		rule := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(c.sel) + ` ?\{([^}]*)\}`).FindString(css)
		if !regexp.MustCompile(`border-radius: ?calc\(var\(--tt-radius-control, ?12px\) / 2\)`).MatchString(rule) {
			t.Errorf("%s: %s does not take the control radius: %q", c.css, c.sel, rule)
		}
		line := `html[data-tt-glyphs="line"] ` + c.sel
		if !strings.Contains(css, line+" .glim-glyph-filled") || !regexp.MustCompile(regexp.QuoteMeta(line)+` ?\{ ?border: ?1.25px solid`).MatchString(css) {
			t.Errorf("%s: the line set does not turn %s into a ring", c.css, c.sel)
		}
	}
}

// TestAGlyphKeepsItsAccentOnALightPage follows GlimStone's --accent-glyph: a
// glyph is a shape and not text, so on a light page only an accent paler than
// 0.86 darkens. One that lights up on a hovered ground takes the ink's step,
// and so does every one with more contrast.
func TestAGlyphKeepsItsAccentOnALightPage(t *testing.T) {
	glyph := func(hue string) string {
		return "oklab(from " + hue + " min(l, var(--sl-glyph-l)) calc(a * min(1, var(--sl-glyph-l) / l)) calc(b * min(1, var(--sl-glyph-l) / l)))"
	}
	for f, want := range map[string][]string{
		"styles/settings.css": {
			"html.tt-popups-on:is(.Theme--white, .Theme--azure) .sl-tab { --sl-glyph-l: .86; --sl-glyph: " + glyph("var(--sl-hue, var(--tt-accent, #FCC419))") + "; }",
			"html.tt-popups-on:is(.Theme--white, .Theme--azure) .sl-tab:where(:hover, :focus-visible) { --sl-glyph-l: .5; }",
			"html.tt-popups-on:is(.Theme--white, .Theme--azure) .sl-tab { --sl-glyph-l: .4; }",
			"html.tt-popups-on .sl-tab .sl-tabico { color: var(--sl-glyph); }",
		},
		"styles/docker.css": {
			"html.tt-popups-on .sl-bubble.sl-light{--sl-glyph-l:.5}",
			"html.tt-popups-on .sl-bubble.sl-light{--sl-glyph-l:.4}",
			"color:" + glyph("var(--sl-tint)") + "}",
		},
	} {
		css := read(t, f)
		for _, w := range want {
			if !strings.Contains(css, w) {
				t.Errorf("%s is missing %q", f, w)
			}
		}
	}
}

// TestAMarkShowsOnALightButton keeps the give and help marks apart from a light
// button's ground, in GlimStone's brand colours for the light theme.
func TestAMarkShowsOnALightButton(t *testing.T) {
	css := read(t, "styles/settings.css")
	for _, want := range []string{
		"html.tt-popups-on:is(.Theme--white, .Theme--azure) #sl-cfg .sl-rbtn-unit { --sl-brand-coffee: #ffcc00; --sl-brand-paypal: #003087; --sl-brand-github: #181717; --sl-brand-discord: #5865f2; }",
		"#sl-cfg .sl-github-mark { color: var(--sl-brand-github); }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("settings.css is missing %q", want)
		}
	}
}

// TestAGlyphTakesTheInkOfAFilledButton covers TowerTorch's neutral rainbow,
// which fills a hovered button with the accent the glyph would take.
func TestAGlyphTakesTheInkOfAFilledButton(t *testing.T) {
	css := read(t, "styles/docker.css")
	filled := strings.Index(css, "html.tt-popups-on.tt-shares-rbneutral .sl-bubble :is(.sl-gh,.sl-x):hover svg{color:inherit}")
	light := strings.Index(css, "html.tt-popups-on .sl-bubble.sl-light :is(.sl-gh,.sl-x):is(:hover,:focus-visible) svg")
	if filled < 0 || filled < light {
		t.Errorf("the ink rule sits at %d, it has to follow the light window's at %d", filled, light)
	}
}

// TestAWindowWithoutAFootKeepsAGapBelowItsLastCard covers a window that names
// no source, where the last card is also the last thing in it.
func TestAWindowWithoutAFootKeepsAGapBelowItsLastCard(t *testing.T) {
	if !strings.Contains(read(t, "styles/docker.css"), "html.tt-popups-on .sl-bubble > :is(.sl-sec,.sl-unmaint-note):last-child{margin-bottom:16px}") {
		t.Error("the last card touches the window's edge")
	}
}

func TestTwoLinksInARowWrapOnANarrowPage(t *testing.T) {
	if !strings.Contains(read(t, "styles/settings.css"), ".sl-row-act .sl-act { flex-wrap: wrap; justify-content: flex-end; }") {
		t.Error("a second link runs out of its card")
	}
}
