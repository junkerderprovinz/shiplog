package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	kitnotify "github.com/junkerderprovinz/parleyport/kit/notify"

	"github.com/junkerderprovinz/shiplog/internal/model"
	"github.com/junkerderprovinz/shiplog/internal/store"
)

// okVerify stubs source verification so tests never hit the network.
func okVerify(context.Context, string) (bool, bool) { return true, true }

type fakeSource struct{ rows []model.UpdateStatus }

func (f fakeSource) List() ([]model.UpdateStatus, error) { return f.rows, nil }
func (f fakeSource) Get(id string) (model.UpdateStatus, error) {
	for _, r := range f.rows {
		if r.Container.ID == id {
			return r, nil
		}
	}
	return model.UpdateStatus{}, store.ErrNotFound
}

type fakeRefresher struct{ called int }

func (f *fakeRefresher) Refresh() { f.called++ }

type fakeOverrides struct {
	m map[string]string
	s map[string]bool
}

func (f *fakeOverrides) SourceOverrides() (map[string]string, error) { return f.m, nil }
func (f *fakeOverrides) SetSourceOverride(repo, source string) error {
	if f.m == nil {
		f.m = map[string]string{}
	}
	f.m[repo] = source
	return nil
}
func (f *fakeOverrides) DeleteSourceOverride(repo string) error { delete(f.m, repo); return nil }

func (f *fakeOverrides) SuppressedUnmaintained() (map[string]bool, error) { return f.s, nil }
func (f *fakeOverrides) SuppressUnmaintained(repo string) error {
	if f.s == nil {
		f.s = map[string]bool{}
	}
	f.s[repo] = true
	return nil
}
func (f *fakeOverrides) UnsuppressUnmaintained(repo string) error { delete(f.s, repo); return nil }

func testAPI() (http.Handler, *fakeRefresher) {
	src := fakeSource{rows: []model.UpdateStatus{
		{Container: model.Container{ID: "a", Name: "immich", Repo: "ghcr.io/x/immich", Tag: "1.2.0"},
			NewestTag: "1.4.0", Kind: model.KindMinor, Risk: model.RiskMedium},
	}}
	ref := &fakeRefresher{}
	a := New(src, &fakeOverrides{}, ref, "")
	a.verify = okVerify
	return a.Handler(), ref
}

func TestOverrideEndpoints(t *testing.T) {
	ovr := &fakeOverrides{}
	ref := &fakeRefresher{}
	a := New(fakeSource{}, ovr, ref, "")
	a.verify = okVerify
	h := a.Handler()

	// PUT a valid override: bare owner/repo is normalised to a github URL.
	body := strings.NewReader(`{"repo":"lscr.io/linuxserver/radarr","source":"Radarr/Radarr"}`)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/override", body))
	if rr.Code != 200 {
		t.Fatalf("PUT code %d: %s", rr.Code, rr.Body.String())
	}
	if got := ovr.m["lscr.io/linuxserver/radarr"]; got != "https://github.com/Radarr/Radarr" {
		t.Fatalf("stored source = %q", got)
	}
	if ref.called == 0 {
		t.Fatalf("PUT did not trigger a refresh")
	}

	// A non-GitHub source is rejected.
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/override", strings.NewReader(`{"repo":"x/y","source":"gitlab.com/a/b"}`)))
	if rr.Code != 400 {
		t.Fatalf("bad source: want 400, got %d", rr.Code)
	}

	// GET lists it.
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/overrides", nil))
	var m map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["lscr.io/linuxserver/radarr"] != "https://github.com/Radarr/Radarr" {
		t.Fatalf("GET overrides = %v", m)
	}

	// DELETE via query param clears it.
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("DELETE", "/api/override?repo=lscr.io/linuxserver/radarr", nil))
	if rr.Code != 200 {
		t.Fatalf("DELETE code %d", rr.Code)
	}
	if _, ok := ovr.m["lscr.io/linuxserver/radarr"]; ok {
		t.Fatalf("override not deleted: %v", ovr.m)
	}

	// A conclusively-nonexistent repo (verify says checked && !exists) is rejected.
	a.verify = func(context.Context, string) (bool, bool) { return false, true }
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/override", strings.NewReader(`{"repo":"x/y","source":"owner/does-not-exist"}`)))
	if rr.Code != 400 {
		t.Fatalf("nonexistent repo: want 400, got %d (%s)", rr.Code, rr.Body.String())
	}
	if _, ok := ovr.m["x/y"]; ok {
		t.Fatalf("nonexistent repo should not be stored")
	}
	// A changelog file is stored by URL; a GitHub file view becomes the raw URL.
	a.verifyFile = func(context.Context, string) string { return "" }
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/override", strings.NewReader(`{"repo":"domoticz/domoticz","source":"https://github.com/domoticz/domoticz/blob/development/History.txt"}`)))
	if rr.Code != 200 {
		t.Fatalf("file source: got %d (%s)", rr.Code, rr.Body.String())
	}
	if got := ovr.m["domoticz/domoticz"]; got != "https://raw.githubusercontent.com/domoticz/domoticz/development/History.txt" {
		t.Fatalf("stored file source = %q", got)
	}
	// A file the check finds wrong is rejected with its reason.
	a.verifyFile = func(context.Context, string) string { return "that file was not found, check the URL" }
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/override", strings.NewReader(`{"repo":"a/b","source":"https://example.org/CHANGES.md"}`)))
	if rr.Code != 400 || !strings.Contains(rr.Body.String(), "not found") {
		t.Fatalf("missing file: want 400 with the reason, got %d (%s)", rr.Code, rr.Body.String())
	}
	if _, ok := ovr.m["a/b"]; ok {
		t.Fatalf("missing file should not be stored")
	}

	// An inconclusive check does not block the save.
	a.verify = func(context.Context, string) (bool, bool) { return false, false }
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/override", strings.NewReader(`{"repo":"x/y","source":"owner/maybe"}`)))
	if rr.Code != 200 {
		t.Fatalf("inconclusive verify should still save: got %d", rr.Code)
	}
}

func TestSuppressionEndpoints(t *testing.T) {
	ovr := &fakeOverrides{}
	ref := &fakeRefresher{}
	a := New(fakeSource{}, ovr, ref, "")
	a.verify = okVerify
	h := a.Handler()

	// PUT suppresses a repo.
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/unmaintained-suppression", strings.NewReader(`{"repo":"ghcr.io/x/myapp"}`)))
	if rr.Code != 200 {
		t.Fatalf("PUT code %d: %s", rr.Code, rr.Body.String())
	}
	if !ovr.s["ghcr.io/x/myapp"] {
		t.Fatalf("stored suppressed = %v", ovr.s)
	}
	if ref.called == 0 {
		t.Fatalf("PUT did not trigger a refresh")
	}

	// A missing repo is rejected.
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/unmaintained-suppression", strings.NewReader(`{}`)))
	if rr.Code != 400 {
		t.Fatalf("empty repo: want 400, got %d", rr.Code)
	}

	// GET lists it.
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/unmaintained-suppressions", nil))
	var m map[string]bool
	if err := json.Unmarshal(rr.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if !m["ghcr.io/x/myapp"] {
		t.Fatalf("GET suppressions = %v", m)
	}

	// DELETE via query param clears it.
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("DELETE", "/api/unmaintained-suppression?repo=ghcr.io/x/myapp", nil))
	if rr.Code != 200 {
		t.Fatalf("DELETE code %d", rr.Code)
	}
	if ovr.s["ghcr.io/x/myapp"] {
		t.Fatalf("suppression not deleted: %v", ovr.s)
	}
}

func TestDeleteTakesTheRepoFromTheBody(t *testing.T) {
	ovr := &fakeOverrides{m: map[string]string{"x/y": "https://github.com/o/r"}, s: map[string]bool{"x/y": true}}
	h := New(fakeSource{}, ovr, &fakeRefresher{}, "").Handler()
	for _, path := range []string{"/api/override", "/api/unmaintained-suppression"} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest("DELETE", path, strings.NewReader(`{"repo":"x/y"}`)))
		if rr.Code != 200 {
			t.Fatalf("DELETE %s: code %d (%s)", path, rr.Code, rr.Body.String())
		}
	}
	if len(ovr.m) != 0 || len(ovr.s) != 0 {
		t.Fatalf("not cleared: overrides %v, suppressions %v", ovr.m, ovr.s)
	}
}

func TestStatusPageRenders(t *testing.T) {
	h, _ := testAPI()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))
	if rr.Code != 200 {
		t.Fatalf("status page code %d", rr.Code)
	}
	body := rr.Body.String()
	for _, want := range []string{`data-repo="ghcr.io/x/immich"`, "srcedit", "suptoggle", "immich"} {
		if !strings.Contains(body, want) {
			t.Fatalf("status page missing %q", want)
		}
	}
}

func TestStatusPageIsMonochromeOnRequest(t *testing.T) {
	h, _ := testAPI()
	for path, mono := range map[string]bool{"/": false, "/?mono=1": true} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest("GET", path, nil))
		if got := strings.Contains(rr.Body.String(), `<html lang="en" data-mono>`); got != mono {
			t.Errorf("GET %s: monochrome %v, want %v", path, got, mono)
		}
		if !mono && !strings.Contains(rr.Body.String(), `<html lang="en">`) {
			t.Errorf("GET %s: the badges lose their colours to a data-mono attribute", path)
		}
	}
}

func TestStatusPageShowsTheKnownVulnerabilities(t *testing.T) {
	src := fakeSource{rows: []model.UpdateStatus{
		{Container: model.Container{ID: "a", Name: "nginx", Repo: "docker.io/library/nginx", Tag: "1.27"}, NewestTag: "1.28", Kind: model.KindMinor, Risk: model.RiskHigh,
			Vulns: &model.Vulns{Scope: model.VulnScopeImage, Critical: 2, High: 4, NewestKnown: true, FixedCritical: 2}},
		{Container: model.Container{ID: "b", Name: "plain", Repo: "docker.io/x/plain", Tag: "1"}},
	}}
	rr := httptest.NewRecorder()
	New(src, &fakeOverrides{}, &fakeRefresher{}, "").Handler().ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))
	body := rr.Body.String()
	if !strings.Contains(body, `<small class="vul">2 critical and 4 high known vulnerabilities, the update closes 2 critical</small>`) {
		t.Errorf("status page lacks the counts: %s", body)
	}
	if strings.Count(body, `class="vul"`) != 1 {
		t.Error("a row without a check shows a vulnerability line")
	}
}

func TestListJSON(t *testing.T) {
	h, _ := testAPI()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/containers", nil))
	if rr.Code != 200 {
		t.Fatalf("code %d", rr.Code)
	}
	var out []model.UpdateStatus
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Container.Name != "immich" {
		t.Fatalf("unexpected body: %s", rr.Body.String())
	}
}

func TestOneJSONFound404(t *testing.T) {
	h, _ := testAPI()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/container/a", nil))
	if rr.Code != 200 {
		t.Fatalf("found: code %d", rr.Code)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/container/zzz", nil))
	if rr.Code != 404 {
		t.Fatalf("missing: want 404, got %d", rr.Code)
	}
}

func TestRefresh(t *testing.T) {
	h, ref := testAPI()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("POST", "/api/refresh", nil))
	if rr.Code != 202 || ref.called != 1 {
		t.Fatalf("refresh: code %d called %d", rr.Code, ref.called)
	}
}

func TestStatusPage(t *testing.T) {
	h, _ := testAPI()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))
	if rr.Code != 200 || !strings.Contains(rr.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("status page: code %d type %q", rr.Code, rr.Header().Get("Content-Type"))
	}
	if !strings.Contains(rr.Body.String(), "immich") {
		t.Fatal("status page missing container name")
	}
	if !strings.Contains(rr.Body.String(), `src="/logo.svg"`) {
		t.Error("status page header does not reference /logo.svg")
	}
	if strings.Contains(rr.Body.String(), "&#9875;") {
		t.Error("status page header uses the anchor glyph instead of the logo")
	}
}

func TestStatusPageBehindTheProxyCallsThroughIt(t *testing.T) {
	h, _ := testAPI()
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-ShipLog-Proxy", "/plugins/shiplog/server/status.php")
	req.Header.Set("X-ShipLog-CSRF", "tok123")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	body := rr.Body.String()
	for _, want := range []string{
		`src="/plugins/shiplog/server/status.php?path=logo"`,
		`href="/plugins/shiplog/server/status.php?path=page&amp;mono=1"`,
		`"tok123"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("status page behind the proxy lacks %s", want)
		}
	}
	if strings.Contains(body, `src="/logo.svg"`) {
		t.Error("status page behind the proxy loads the logo from the engine's own path")
	}
}

func TestStatusPageServedByTheEngineCallsItDirectly(t *testing.T) {
	h, _ := testAPI()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/?mono=1", nil))
	body := rr.Body.String()
	if !strings.Contains(body, `href="?"`) {
		t.Error("the colour toggle does not point at the page itself")
	}
	if strings.Contains(body, "status.php") {
		t.Error("status page served by the engine refers to the plugin's proxy")
	}
}

func TestLogo(t *testing.T) {
	h, _ := testAPI()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/logo.svg", nil))
	if rr.Code != 200 {
		t.Fatalf("logo: code %d", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "image/svg+xml") {
		t.Errorf("logo: Content-Type = %q, want image/svg+xml", ct)
	}
	if !strings.Contains(rr.Body.String(), "<svg") {
		t.Error("logo: body is not an SVG document")
	}
}

func TestUnknownPath404(t *testing.T) {
	h, _ := testAPI()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/nope", nil))
	if rr.Code != 404 {
		t.Fatalf("unknown path: want 404, got %d", rr.Code)
	}
}

func TestVerifyChangelogFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/History.txt":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("Version 1.0\n"))
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html></html>"))
		case "/busy":
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	for path, want := range map[string]string{
		"/History.txt": "",
		"/busy":        "",
		"/page":        "web page",
		"/gone":        "not found",
	} {
		got := verifyChangelogFile(context.Background(), srv.Client(), srv.URL+path)
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
}

func TestTheFileCheckNeverReachesTheLocalNetwork(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("Version 1.0")) }))
	defer srv.Close()
	a := New(nil, nil, nil, "")
	if got := a.verifyFile(context.Background(), srv.URL+"/History.txt"); !strings.Contains(got, "local network") {
		t.Errorf("a file on 127.0.0.1 gives %q, want a refusal", got)
	}
}

func TestAnOverrideIntoTheLocalNetworkIsRefused(t *testing.T) {
	ovr := &fakeOverrides{}
	a := New(fakeSource{}, ovr, &fakeRefresher{}, "")
	a.verifyFile = func(context.Context, string) string { return "" }
	h := a.Handler()
	for _, src := range []string{"http://127.0.0.1:8484/api/containers", "http://169.254.169.254/latest/meta-data/x", "http://192.168.20.11/CHANGES.md", "http://[::1]/CHANGES.md"} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/override", strings.NewReader(`{"repo":"a/b","source":"`+src+`"}`)))
		if rr.Code != 400 || !strings.Contains(rr.Body.String(), "local network") {
			t.Errorf("%s: got %d (%s)", src, rr.Code, rr.Body.String())
		}
	}
	if _, ok := ovr.m["a/b"]; ok {
		t.Error("an address inside was stored")
	}
}

type fakeDocker struct{ cs []model.Container }

func (f fakeDocker) List(context.Context) ([]model.Container, error) { return f.cs, nil }

type fakeMessenger struct{ events []kitnotify.Event }

func (f *fakeMessenger) Send(_ context.Context, e kitnotify.Event) error {
	f.events = append(f.events, e)
	return nil
}

func TestAppliedComparesRunningDigest(t *testing.T) {
	ref, msg := &fakeRefresher{}, &fakeMessenger{}
	h := New(fakeSource{}, &fakeOverrides{}, ref, "").WithUpdateCheck(fakeDocker{cs: []model.Container{
		{Name: "Matrix", Digest: "sha256:new"},
		{Name: "Nextcloud", Digest: "sha256:old"},
	}}, msg).Handler()

	for _, tc := range []struct {
		name string
		want bool
	}{{"Matrix", true}, {"Nextcloud", false}, {"Gone", false}} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/applied?name="+tc.name+"&digest=sha256:new", nil))
		var got map[string]bool
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got["applied"] != tc.want {
			t.Errorf("%s: status %d body %s, want applied=%v", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
	}
	if ref.called != 3 {
		t.Errorf("refresh called %d times, want once per check", ref.called)
	}
	if len(msg.events) != 2 || !strings.Contains(msg.events[0].Title, "Nextcloud") || !strings.Contains(msg.events[1].Title, "Gone") ||
		msg.events[0].Severity != kitnotify.SeverityFailure {
		t.Errorf("notifications %+v, want a failure for each container left on the old image", msg.events)
	}
}

func TestAppliedNeedsNameAndDigest(t *testing.T) {
	h := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithUpdateCheck(fakeDocker{}, nil).Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/applied?name=Matrix", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}

func TestPinnedAdvisoryIsNotCountedAsUpdate(t *testing.T) {
	src := fakeSource{rows: []model.UpdateStatus{
		{Container: model.Container{ID: "w", Name: "wyoming-openai", Repo: "ghcr.io/roryeckel/wyoming_openai", Tag: "0.6.1"},
			RunningVersion: "0.6.1", NewestTag: "0.7.0", Kind: model.KindNone, Risk: model.RiskNone, NewerVersion: "0.7.0"},
		{Container: model.Container{ID: "a", Name: "immich", Repo: "ghcr.io/x/immich", Tag: "1.2.0"},
			NewestTag: "1.4.0", Kind: model.KindMinor, Risk: model.RiskMedium},
	}}
	h := New(src, &fakeOverrides{}, &fakeRefresher{}, "").Handler()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))
	body := rr.Body.String()
	if !strings.Contains(body, "2 containers &middot; 1 with updates") {
		t.Errorf("only the real update counts, page was: %.300s", body)
	}
	if !strings.Contains(body, "pinned, <span class=\"new\">0.7.0</span> available") {
		t.Errorf("the page must name the newer version of the pinned container")
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/container/w", nil))
	if !strings.Contains(rr.Body.String(), `"newer_version":"0.7.0"`) {
		t.Errorf("the Docker tab and the settings page read newer_version: %s", rr.Body.String())
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/container/a", nil))
	if strings.Contains(rr.Body.String(), "newer_version") {
		t.Errorf("newer_version is omitted when empty: %s", rr.Body.String())
	}
}

// TestThePhoneViewStacksEachContainer gives every cell its column's name and
// turns each row into a card on a narrow screen, so nothing scrolls sideways.
func TestThePhoneViewStacksEachContainer(t *testing.T) {
	h, _ := testAPI()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))
	page := rr.Body.String()
	heads := regexp.MustCompile(`<th>([^<]+)</th>`).FindAllStringSubmatch(page, -1)
	row := regexp.MustCompile(`(?s)<tbody>\s*<tr>(.*?)</tr>`).FindStringSubmatch(page)
	if len(heads) != 5 || row == nil {
		t.Fatalf("heads %v, row %v", heads, row)
	}
	cells := regexp.MustCompile(`<td[^>]*>`).FindAllString(row[1], -1)
	if len(cells) != len(heads) {
		t.Fatalf("%d cells for %d heads", len(cells), len(heads))
	}
	for i, c := range cells {
		if want := `data-label="` + heads[i][1] + `"`; !strings.Contains(c, want) {
			t.Errorf("cell %d %s lacks %s", i, c, want)
		}
	}
	narrow := regexp.MustCompile(`(?s)@media \(max-width: 720px\) \{(.*?)\n  \}`).FindStringSubmatch(page)
	if narrow == nil {
		t.Fatal("the page has no narrow layout")
	}
	for _, want := range []string{"thead{display:none}", "tr{display:block", "td{display:block", "td::before{content:attr(data-label)", "header{flex-wrap:wrap", ".srcin{width:100%"} {
		if !strings.Contains(narrow[1], want) {
			t.Errorf("the narrow layout lacks %q", want)
		}
	}
}

// TestTheSourceBoxOpensOnlyOnSource keeps the source field folded away until
// its button opens it, which a display rule of its own would override.
func TestTheSourceBoxOpensOnlyOnSource(t *testing.T) {
	h, _ := testAPI()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(rr.Body.String(), ".srcbox[hidden]{display:none}") {
		t.Error("a closed source box still shows")
	}
}
