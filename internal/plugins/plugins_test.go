package plugins

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/shiplog/internal/cafeed"
)

// plg writes a manifest in the shape real plugins use: entities that refer
// to other entities, and release notes with a bare &.
func plg(version, min string, notes ...string) string {
	minAttr := ""
	if min != "" {
		minAttr = ` min="` + min + `"`
	}
	return `<?xml version='1.0' standalone='yes'?>
<!DOCTYPE PLUGIN [
<!ENTITY name		"demo.plugin">
<!ENTITY author		"someone">
<!ENTITY version	"` + version + `">
<!ENTITY gitURL		"https://raw.githubusercontent.com/someone/&name;/main">
<!ENTITY pluginURL	"&gitURL;/&name;.plg">
]>

<PLUGIN name="&name;" author="&author;" version="&version;" pluginURL="&pluginURL;" support="https://forums.unraid.net/x"` + minAttr + `>

<CHANGES>
` + strings.Join(notes, "\n\n") + `
</CHANGES>

<FILE Run="/bin/bash"><INLINE>echo hi</INLINE></FILE>
</PLUGIN>
`
}

type host struct {
	t                        *testing.T
	boot, installed, fetched string
}

func newHost(t *testing.T) *host {
	t.Helper()
	root := t.TempDir()
	h := &host{t: t, boot: filepath.Join(root, "boot"), installed: filepath.Join(root, "installed"), fetched: filepath.Join(root, "fetched")}
	for _, d := range []string{h.boot, h.installed, h.fetched} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

// install puts the .plg on the flash and links it from the installed list,
// as Unraid does.
func (h *host) install(file, body string) {
	h.t.Helper()
	target := filepath.Join(h.boot, file)
	if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
		h.t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(h.installed, file)); err != nil {
		h.t.Fatal(err)
	}
}

func (h *host) fetch(file, body string) {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.fetched, file), []byte(body), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *host) scan(unraid string) []Plugin {
	h.t.Helper()
	ps, err := (&Scanner{Installed: h.installed, Fetched: h.fetched, Unraid: func() string { return unraid }}).Scan()
	if err != nil {
		h.t.Fatal(err)
	}
	return ps
}

func TestParseExpandsNestedEntities(t *testing.T) {
	m, err := Parse([]byte(plg("2026.10.12", "6.12.0", "###2026.10.12\n- Fixed: this & that")))
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "demo.plugin" || m.Version != "2026.10.12" || m.Min != "6.12.0" ||
		m.URL != "https://raw.githubusercontent.com/someone/demo.plugin/main/demo.plugin.plg" {
		t.Errorf("manifest = %+v", m)
	}
	if !strings.Contains(m.Changes, "this & that") {
		t.Errorf("changes = %q", m.Changes)
	}
}

// entityPlg declares the given entities and uses them where the test says.
func entityPlg(entities, attrs, notes string) string {
	return "<?xml version='1.0'?>\n<!DOCTYPE PLUGIN [\n" + entities + "]>\n" +
		`<PLUGIN name="demo" version="1.0" pluginURL="https://example.com/demo.plg"` + attrs + ">\n<CHANGES>\n" + notes + "\n</CHANGES>\n</PLUGIN>\n"
}

// laughs declares l0 to l<levels>, each ten of the one before.
func laughs(levels int) string {
	s := `<!ENTITY l0 "0123456789">` + "\n"
	for i := 1; i <= levels; i++ {
		s += fmt.Sprintf(`<!ENTITY l%d "%s">`, i, strings.Repeat(fmt.Sprintf("&l%d;", i-1), 10)) + "\n"
	}
	return s
}

func TestParseStopsEntitiesThatExpandPastTheLimit(t *testing.T) {
	big := `<!ENTITY big "` + strings.Repeat("x", 2000) + `">` + "\n"
	for _, c := range []struct {
		name, plg string
	}{
		{"nested entities", entityPlg(laughs(6), ` support="&l6;"`, "")},
		{"one entity repeated in the notes", entityPlg(big, "", strings.Repeat("&big;", 600))},
		{"one entity repeated in an attribute", entityPlg(big, ` support="`+strings.Repeat("&big;", 600)+`"`, "")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if len(c.plg) > 1<<20 {
				t.Fatalf("the file itself is %d bytes", len(c.plg))
			}
			if _, err := Parse([]byte(c.plg)); !errors.Is(err, errExpansion) {
				t.Errorf("err = %v, want %v", err, errExpansion)
			}
		})
	}
}

func TestParseExpandsEntitiesUpToTheLimit(t *testing.T) {
	big := `<!ENTITY big "` + strings.Repeat("x", 2000) + `">` + "\n"
	m, err := Parse([]byte(entityPlg(big, "", strings.Repeat("&big;", 400))))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Changes) != 800000 {
		t.Errorf("changes are %d bytes, want 800000", len(m.Changes))
	}
}

func TestReadFileRefusesAManifestOverTheSizeLimit(t *testing.T) {
	dir := t.TempDir()
	line := "- Fixed: a long line of release notes\n"
	write := func(name string, size int) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(plg("2026.01.01", "", strings.Repeat(line, size/len(line)))), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if _, err := ReadFile(write("big.plg", maxManifest+1)); !errors.Is(err, errTooLarge) {
		t.Errorf("over the limit: err = %v, want %v", err, errTooLarge)
	}
	if m, err := ReadFile(write("fits.plg", maxManifest-4096)); err != nil || m.Version != "2026.01.01" {
		t.Errorf("under the limit: %v, version %q", err, m.Version)
	}
}

func TestANewerFetchedPlgIsAnUpdate(t *testing.T) {
	h := newHost(t)
	h.install("demo.plg", plg("2026.01.01", ""))
	h.fetch("demo.plg", plg("2026.03.01", "", "###2026.03.01\n- New", "###2026.02.01\n- Middle", "###2026.01.01\n- Installed"))
	ps := h.scan("7.2.0")
	if len(ps) != 1 {
		t.Fatalf("plugins = %+v", ps)
	}
	p := ps[0]
	if p.State != StateAvailable || p.Installed != "2026.01.01" || p.Latest != "2026.03.01" || p.File != "demo.plg" {
		t.Errorf("plugin = %+v", p)
	}
	if want := "###2026.03.01\n- New\n\n###2026.02.01\n- Middle"; p.Changes != want {
		t.Errorf("changes = %q, want %q", p.Changes, want)
	}
	if p.CheckedAt.IsZero() || time.Since(p.CheckedAt) > time.Minute {
		t.Errorf("checkedAt = %v", p.CheckedAt)
	}
}

func TestTheSameOrAnOlderFetchedPlgIsCurrent(t *testing.T) {
	h := newHost(t)
	h.install("a.plg", plg("2026.03.01", ""))
	h.fetch("a.plg", plg("2026.03.01", ""))
	h.install("b.plg", plg("2026.03.01", ""))
	h.fetch("b.plg", plg("2026.02.01", ""))
	for _, p := range h.scan("") {
		if p.State != StateCurrent {
			t.Errorf("%s = %+v, want current", p.File, p)
		}
	}
}

// Like an up-to-date container, a current plugin shows the notes of the
// release it runs.
func TestACurrentPluginShowsTheNotesOfItsRelease(t *testing.T) {
	h := newHost(t)
	notes := []string{"###2026.03.01\n- Running", "###2026.02.01\n- Older"}
	h.install("demo.plg", plg("2026.03.01", "", notes...))
	h.fetch("demo.plg", plg("2026.03.01", "", notes...))
	if ps := h.scan(""); ps[0].Changes != "###2026.03.01\n- Running" {
		t.Errorf("changes = %q", ps[0].Changes)
	}
}

func TestRunningFallsBackToTheNewestSection(t *testing.T) {
	if got := Running("###2.0\n- Two\n\n###1.0\n- One", "1.5"); got != "###2.0\n- Two" {
		t.Errorf("got %q", got)
	}
	if got := Running("###2.0\n- Two\n\n###1.0\n- One", "1.0"); got != "###1.0\n- One" {
		t.Errorf("got %q", got)
	}
}

func TestWithoutACheckSinceBootThePluginIsUnchecked(t *testing.T) {
	h := newHost(t)
	h.install("demo.plg", plg("2026.01.01", ""))
	if ps := h.scan(""); len(ps) != 1 || ps[0].State != StateUnchecked || ps[0].Latest != "" || ps[0].Changes != "" {
		t.Errorf("plugins = %+v", ps)
	}
}

// plugin update refuses a release whose min is above the running Unraid.
func TestAReleaseForANewerUnraidIsIncompatible(t *testing.T) {
	h := newHost(t)
	h.install("demo.plg", plg("2026.01.01", ""))
	h.fetch("demo.plg", plg("2026.03.01", "7.3.0"))
	if ps := h.scan("7.2.4"); ps[0].State != StateIncompatible || !ps[0].HasUpdate() {
		t.Errorf("on 7.2.4: %+v", ps[0])
	}
	if ps := h.scan("7.3.0"); ps[0].State != StateAvailable {
		t.Errorf("on 7.3.0: %+v", ps[0])
	}
}

// Like `plugin checkall`: the OS plugin, plain files, dangling links and
// plugins without a pluginURL are not plugins to update.
func TestTheScanSkipsWhatUnraidDoesNotUpdate(t *testing.T) {
	h := newHost(t)
	h.install("unRAIDServer.plg", plg("7.2.4", ""))
	h.install("good.plg", plg("2026.01.01", ""))
	if err := os.WriteFile(filepath.Join(h.installed, "plain.plg"), []byte(plg("1", "")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(h.boot, "gone.plg"), filepath.Join(h.installed, "gone.plg")); err != nil {
		t.Fatal(err)
	}
	h.install("local.plg", `<?xml version='1.0'?><PLUGIN name="local" version="1"></PLUGIN>`)
	h.install("broken.plg", "not xml at all")
	ps := h.scan("")
	if len(ps) != 1 || ps[0].File != "good.plg" {
		t.Errorf("plugins = %+v, want good.plg alone", ps)
	}
}

func TestCompareVersionsReadsUnraidVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"7.2.0", "7.2.0", 0}, {"7.2.0", "7.10.0", -1}, {"6.12.10", "6.12.9", 1},
		{"7.2", "7.2.0", 0}, {"7.2.0-rc.1", "7.2.0", -1}, {"7.2.0-rc.2", "7.2.0-rc.1", 1},
	} {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestReadUnraidVersion(t *testing.T) {
	p := filepath.Join(t.TempDir(), "unraid-version")
	if err := os.WriteFile(p, []byte("version=\"7.2.4\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ReadUnraidVersion(p); got != "7.2.4" {
		t.Errorf("got %q", got)
	}
	if got := ReadUnraidVersion(p + ".missing"); got != "" {
		t.Errorf("missing file: got %q", got)
	}
}

// Real notes carry old headings with typos, such as ###2033.02.18 below
// ###2025.11.18, which must not come back as news.
func TestTheNotesStopAtTheInstalledRelease(t *testing.T) {
	notes := "###2026.10.12\n- New\n\n###2025.08.07\n- Installed\n\n###2033.02.18\n- Typo year"
	if got, want := Newer(notes, "2025.08.07"), "###2026.10.12\n- New"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Shaped like user.scripts.enhanced: a title after each version.
const titledNotes = `###2026.08.29 - Fixed duplicate section titles
- Fixed section titles showing twice in Unraid's "Non-tabbed" page view
- Fixed missing icon in plugin list

###2026.08.09 - New Setting: Remove Limits and adjustments
- Custom Class character limit raised from 30 to 40

###2025.12.26 - Hotfix
- Fixed an issue where the 'user.scripts.enhanced.cfg' file was missing

###2025.12.24 - New Features and improvements
- List View Separators: Adds line between each script in List View (optional)`

// Shaped like the plugins that add each release at the bottom.
const oldestFirstNotes = `##Disk Location
###2024.01.05
- Initial release

###2024.03.10
- Added: drive temperatures
- Fixed: tray numbering & colours

###2024.06.01
- Fixed: crash on Unraid 6.12.10

###2024.09.22b
- Added: dark theme`

// Shaped like tailscale: CDATA, sub-headings in a section, a closing line.
const subheadedNotes = `
### 2026.11.21.1758

### 🧰 Maintenance

- Update Tailscale to 1.104.7 ([#124](https://github.com/unraid/unraid-tailscale/pull/124))

### 2026.11.11.1611

### 🧰 Maintenance

- Update Tailscale to 1.104.6 ([#123](https://github.com/unraid/unraid-tailscale/pull/123))

For older releases, see https://github.com/unraid/unraid-tailscale/releases`

var versionHeading = regexp.MustCompile(`^#{2,4} ?[0-9]`)

func TestNewerKeepsTheSectionsAfterTheInstalledRelease(t *testing.T) {
	for _, c := range []struct {
		name, notes, installed string
		want                   []string
	}{
		{"headings with a title", titledNotes, "2025.12.26", []string{
			"###2026.08.29 - Fixed duplicate section titles",
			"###2026.08.09 - New Setting: Remove Limits and adjustments",
		}},
		{"only the newest heading has a title", "###2026.10.12 - hotfix\n- Fixed: NVMe partitions\n\n###2026.09.15\n- Fixed: exFAT\n\n###2025.08.07\n- Installed",
			"2025.08.07", []string{"###2026.10.12 - hotfix", "###2026.09.15"}},
		{"oldest first", oldestFirstNotes, "2024.03.10", []string{"###2024.06.01", "###2024.09.22b"}},
		{"oldest first with a typo in an old year", "###2022.01.01\n- One\n\n###2033.02.18\n- Typo\n\n###2023.01.01\n- Installed\n\n###2023.05.01\n- New",
			"2023.01.01", []string{"###2023.05.01"}},
		{"sub-headings inside a section", subheadedNotes, "2026.11.11.1611", []string{"### 2026.11.21.1758"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := Newer(c.notes, c.installed)
			var heads []string
			for _, l := range strings.Split(got, "\n") {
				if versionHeading.MatchString(l) {
					heads = append(heads, l)
				}
			}
			if strings.Join(heads, "|") != strings.Join(c.want, "|") {
				t.Errorf("headings = %q, want %q\nnotes:\n%s", heads, c.want, got)
			}
		})
	}
}

func TestNewerKeepsEachSectionWhole(t *testing.T) {
	got := Newer(oldestFirstNotes, "2024.01.05")
	want := "###2024.03.10\n- Added: drive temperatures\n- Fixed: tray numbering & colours\n\n###2024.06.01\n- Fixed: crash on Unraid 6.12.10\n\n###2024.09.22b\n- Added: dark theme"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := Newer(subheadedNotes, "2026.11.11.1611"); !strings.Contains(got, "### 🧰 Maintenance\n\n- Update Tailscale to 1.104.7") || strings.Contains(got, "1.104.6") {
		t.Errorf("sub-headed section = %q", got)
	}
}

func TestRunningFindsTheInstalledSectionInEitherOrder(t *testing.T) {
	for _, c := range []struct {
		name, notes, installed, want string
	}{
		{"titled heading", titledNotes, "2025.12.26", "###2025.12.26 - Hotfix\n- Fixed an issue where the 'user.scripts.enhanced.cfg' file was missing"},
		{"oldest first", oldestFirstNotes, "2024.06.01", "###2024.06.01\n- Fixed: crash on Unraid 6.12.10"},
		{"oldest first falls back to the newest", oldestFirstNotes, "2025.01.01", "###2024.09.22b\n- Added: dark theme"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Running(c.notes, c.installed); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestNotesWithoutVersionHeadingsComeBackWhole(t *testing.T) {
	if got := Newer("Bug fixes & speedups.", "1.0"); got != "Bug fixes & speedups." {
		t.Errorf("got %q", got)
	}
}

type feed map[string]cafeed.Result

func (f feed) LookupPlugin(pluginURL string) (cafeed.Result, bool) {
	res, ok := f[pluginURL]
	return res, ok
}

func TestAPluginCarriesWhatCASaysOfIt(t *testing.T) {
	const url = "https://raw.githubusercontent.com/someone/demo.plugin/main/demo.plugin.plg"
	for _, tc := range []struct {
		name     string
		res      cafeed.Result
		listed   bool
		ca, note string
	}{
		{"listed", cafeed.Result{Listed: true, Note: "Fine"}, true, "", ""},
		{"deprecated", cafeed.Result{Listed: true, Deprecated: true, Note: "Use the NG plugin"}, true, CADeprecated, "Use the NG plugin"},
		{"removed", cafeed.Result{Note: "Breaks the array start"}, true, CARemoved, "Breaks the array start"},
		{"unknown", cafeed.Result{}, false, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHost(t)
			h.install("demo.plg", plg("2026.01.01", ""))
			f := feed{}
			if tc.listed {
				f[url] = tc.res
			}
			ps, err := (&Scanner{Installed: h.installed, Fetched: h.fetched, CA: f}).Scan()
			if err != nil || len(ps) != 1 {
				t.Fatalf("plugins = %+v, %v", ps, err)
			}
			if ps[0].CA != tc.ca || ps[0].CANote != tc.note {
				t.Errorf("ca = %q, note = %q, want %q, %q", ps[0].CA, ps[0].CANote, tc.ca, tc.note)
			}
		})
	}
}

func TestAScanWithoutTheFeedSaysNothingOfCA(t *testing.T) {
	h := newHost(t)
	h.install("demo.plg", plg("2026.01.01", ""))
	if p := h.scan("7.2.0")[0]; p.CA != "" || p.CANote != "" {
		t.Errorf("plugin = %+v", p)
	}
}
