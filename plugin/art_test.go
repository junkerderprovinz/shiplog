package plugin

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var artPart = regexp.MustCompile(`<g data-part="([\w-]+)"( class="([^"]*)")?>`)

// checkHousePicture holds a picture to GlimStone's house style: it comes together on the motion
// engine, its parts carry only their layer and rise in order, it stands on no plinth, shadow
// band or water line, and it keeps moving once it has landed without a stray spark.
func checkHousePicture(t *testing.T, where, svg string) {
	t.Helper()
	if !regexp.MustCompile(`<svg viewBox="[\d. ]+" class="glim-art glim-art-scene"`).MatchString(svg) {
		t.Errorf("%s: not a house picture: %.80s", where, svg)
	}
	parts := artPart.FindAllStringSubmatch(svg, -1)
	if len(parts) == 0 {
		t.Fatalf("%s: no parts", where)
	}
	last := 0
	for _, p := range parts {
		layer := 0
		if p[3] != "" {
			if !regexp.MustCompile(`^glim-art-l[1-7]$`).MatchString(p[3]) {
				t.Errorf("%s: part %s carries %q", where, p[1], p[3])
				continue
			}
			layer = int(p[3][len(p[3])-1] - '0')
		}
		if layer < last {
			t.Errorf("%s: part %s comes in before the one under it", where, p[1])
		}
		last = layer
	}
	if !strings.Contains(svg, "glim-art-pop glim-art-idle") {
		t.Errorf("%s: nothing keeps moving once the picture has landed", where)
	}
	if m := regexp.MustCompile(`data-part="(plinth|shadow|ground|water)"`).FindString(svg); m != "" {
		t.Errorf("%s: the picture stands on %s", where, m)
	}
	if strings.Contains(svg, `data-part="mote`) || strings.Contains(svg, "orbit-keep") {
		t.Errorf("%s: a stray spark", where)
	}
}

// shipPicture is the picture of no containers: the ship, its bridge, and the container on the hook.
func shipPicture(t *testing.T, where, page string) string {
	t.Helper()
	svg := regexp.MustCompile(`(?s)<svg viewBox="[^"]*" class="glim-art glim-art-scene".*?</svg>`).FindString(page)
	checkHousePicture(t, where, svg)
	for _, name := range []string{"hull", "bridge", "container"} {
		if !strings.Contains(svg, `data-part="`+name+`"`) {
			t.Errorf("%s: the ship picture has no %s", where, name)
		}
	}
	return svg
}

func TestNoContainersForAutoUpdateShowTheEmptyShip(t *testing.T) {
	page := read(t, "shiplog.page")
	box := regexp.MustCompile(`(?s)<div class="glim-empty" id="sl-au-ct-empty" hidden>.*?</div>`).FindString(page)
	if box == "" {
		t.Fatal("the auto-update card has no empty state")
	}
	shipPicture(t, "auto-update", box)
	if !strings.Contains(box, `<span class="glim-empty-art" aria-hidden="true">`) || !strings.Contains(box, `<p class="glim-empty-title"><?=$slE($L['s_au_ct_none'])?></p>`) {
		t.Error("the empty state is not GlimStone's picture over one title")
	}
	js := read(t, "scripts/settings.js")
	if !strings.Contains(js, `byId("sl-au-ct-empty").hidden = !!msg || box.children.length > 0;`) {
		t.Error("the empty state does not show exactly when the list has nothing and nothing else is said")
	}
	if strings.Contains(js, "T.s_au_ct_none") {
		t.Error("the hint line still says there are no containers")
	}
	if !strings.Contains(read(t, "styles/glim-art.css"), ".glim-empty[hidden] { display: none; }") {
		t.Error("a hidden empty state would still show")
	}
	if !strings.Contains(page, "styles/glim-art.css") {
		t.Error("the page does not load the picture engine")
	}
}

func TestTheStatusPageWithoutContainersShowsTheEmptyShip(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "internal", "api", "status.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	empty := page[strings.Index(page, "{{else}}"):]
	shipPicture(t, "status page", empty)
	if !strings.Contains(empty, "No containers yet. The first poll is running, refresh in a moment.") {
		t.Error("the status page lost the line that says to refresh")
	}
	if !strings.Contains(page, ".glim-art-fill-accent{fill:var(--art-accent)}") {
		t.Error("the status page does not colour the picture")
	}
}

func TestEveryMotionLevelAnswersEveryPictureDial(t *testing.T) {
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(read(t, "styles/glim-art.css"), "")
	dials := func(block string) string {
		var out []string
		for _, m := range regexp.MustCompile(`(--motion-art-[\w-]+):`).FindAllStringSubmatch(block, -1) {
			out = append(out, m[1])
		}
		return strings.Join(out, ",")
	}
	block := func(sel string, from int) string {
		at := strings.Index(css[from:], sel+" {") + from
		return css[at : at+strings.Index(css[at:], "}")]
	}
	gate := strings.Index(css, "@media (prefers-reduced-motion: no-preference)")
	still := dials(block("html", 0))
	if strings.Count(still, ",") != 5 {
		t.Fatalf("the still block sets %s", still)
	}
	for _, sel := range []string{"html", `html[data-tt-motion="subtle"]`, `html[data-tt-motion="off"]`} {
		if got := dials(block(sel, gate)); got != still {
			t.Errorf("%s sets %s, want %s", sel, got, still)
		}
	}
	if regexp.MustCompile(`data-tt-motion="(wild|storm)"`).MatchString(css) {
		t.Error("a rule names a lively level")
	}
}

// TestThePicturesStandOffALightCard keeps GlimStone's shares of the text colour
// in the light pictures: 28% in a body and 12% in an opening.
func TestThePicturesStandOffALightCard(t *testing.T) {
	css := read(t, "styles/glim-art.css")
	for _, sel := range []string{"html:is(.Theme--white, .Theme--azure) .glim-art {", "html.tt-popups-on:is(.Theme--white, .Theme--azure) .glim-art {"} {
		rule := css[strings.Index(css, sel):]
		rule = rule[:strings.Index(rule, "}")]
		for role, share := range map[string]string{"stone": "28%", "deep": "12%"} {
			if !regexp.MustCompile(`--art-` + role + `: color-mix\([^;]*var\(--(tt-)?text(-color)?, #[0-9a-f]{6}\) ` + share).MatchString(rule) {
				t.Errorf("%s --art-%s does not take %s of the text colour", sel, role, share)
			}
		}
	}
}
