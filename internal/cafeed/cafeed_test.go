package cafeed

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/shiplog/internal/templates"
)

func feedFrom(entries []Entry, blacklisted map[string]string, previous *Feed) *Feed {
	byName, byRepo, byTemplateURL := indexEntries(entries)
	return &Feed{
		byName: byName, byRepo: byRepo, byTemplateURL: byTemplateURL,
		templateRepos: indexTemplateRepos(entries, nil),
		blacklisted:   blacklisted, previous: previous,
	}
}

func TestLookupListedAndHealthy(t *testing.T) {
	f := feedFrom([]Entry{{Name: "OpenCloud", Repository: "junkerderprovinz/opencloud"}}, nil, nil)
	res, ok := f.Lookup("OpenCloud", "docker.io/junkerderprovinz/opencloud", "")
	if !ok || !res.Listed || res.Deprecated {
		t.Fatalf("want listed/healthy/ok, got %+v ok=%v", res, ok)
	}
}

func TestLookupDeprecatedIsNotAbsent(t *testing.T) {
	f := feedFrom([]Entry{{
		Name: "HandBrake", Repository: "coppit/handbrake",
		Deprecated: true, ModeratorComment: "A better supported and more up to date app is available from DJoss",
	}}, nil, nil)
	res, ok := f.Lookup("HandBrake", "docker.io/coppit/handbrake", "")
	if !ok {
		t.Fatal("want ok")
	}
	if !res.Listed {
		t.Error("a deprecated app is still listed")
	}
	if !res.Deprecated || res.Note == "" {
		t.Errorf("want Deprecated=true with a note, got %+v", res)
	}
}

func TestLookupAbsentWithNoPreviousCrawlIsInconclusive(t *testing.T) {
	f := feedFrom([]Entry{{Name: "OtherApp", Repository: "x/y"}}, nil, nil)
	_, ok := f.Lookup("GoneApp", "x/gone", "")
	if ok {
		t.Fatal("an absence with no previous crawl to confirm against must be inconclusive (ok=false)")
	}
}

func TestLookupAbsentPresentInPreviousCrawlIsInconclusive(t *testing.T) {
	prev := feedFrom([]Entry{{Name: "FlakyApp", Repository: "x/flaky"}}, nil, nil)
	cur := feedFrom([]Entry{{Name: "OtherApp", Repository: "x/y"}}, nil, prev)
	_, ok := cur.Lookup("FlakyApp", "x/flaky", "")
	if ok {
		t.Fatal("present last crawl and absent in this one must be inconclusive")
	}
}

// A sibling template from the same repository is still listed, so CA crawls
// it and an app missing from both crawls really was pulled.
func TestLookupAbsentConfirmedAcrossTwoCrawls(t *testing.T) {
	sibling := Entry{Name: "OtherApp", Repository: "x/y", TemplateURL: "https://raw.githubusercontent.com/x/tpl/main/other.xml"}
	prev := feedFrom([]Entry{sibling}, nil, nil)
	cur := feedFrom([]Entry{sibling}, nil, prev)
	res, ok := cur.Lookup("TrulyGoneApp", "x/gone", "https://raw.githubusercontent.com/x/tpl/main/gone.xml")
	if !ok || res.Listed {
		t.Fatalf("absent from both crawls must be confirmed not-listed, got %+v ok=%v", res, ok)
	}
}

// An app whose template lives in a repository CA never crawled is absent by
// nature, so its absence proves nothing.
func TestLookupAbsentFromUncrawledTemplateRepoIsInconclusive(t *testing.T) {
	sibling := Entry{Name: "OtherApp", Repository: "x/y", TemplateURL: "https://raw.githubusercontent.com/x/tpl/main/other.xml"}
	prev := feedFrom([]Entry{sibling}, nil, nil)
	cur := feedFrom([]Entry{sibling}, nil, prev)
	for _, tmpl := range []string{
		"https://raw.githubusercontent.com/me/own-app/main/unraid/own-app.xml", // own public repo
		"https://raw.githubusercontent.com/me/private-templates/main/x.xml",    // own private repo
		"https://git.example.org/me/app/raw/branch/main/app.xml",               // not a host CA crawls
		"", // hand-authored template, no TemplateURL
	} {
		if res, ok := cur.Lookup("OwnApp", "ghcr.io/me/own-app", tmpl); ok {
			t.Errorf("template %q: absent from a repo CA never crawled must be inconclusive, got %+v", tmpl, res)
		}
	}
}

func TestLookupBlacklisted(t *testing.T) {
	f := feedFrom(
		[]Entry{{Name: "BadApp", Repository: "x/bad"}},
		map[string]string{"x/bad": "Repository no longer exists on dockerHub"},
		nil,
	)
	res, ok := f.Lookup("BadApp", "docker.io/x/bad", "")
	if !ok || res.Listed || res.Note == "" {
		t.Fatalf("blacklisted must read not-listed with a reason, got %+v ok=%v", res, ok)
	}
}

func TestLookupAmbiguousNameDisambiguatedByRepo(t *testing.T) {
	f := feedFrom([]Entry{
		{Name: "HandBrake", Repository: "coppit/handbrake", Deprecated: true, ModeratorComment: "superseded"},
		{Name: "HandBrake", Repository: "jlesage/handbrake"},
	}, nil, nil)
	res, ok := f.Lookup("HandBrake", "docker.io/jlesage/handbrake", "")
	if !ok {
		t.Fatal("want ok")
	}
	if res.Deprecated {
		t.Error("matched coppit's deprecated entry instead of jlesage's")
	}
}

func TestLookupAmbiguousNameDisambiguatedByTemplateURL(t *testing.T) {
	f := feedFrom([]Entry{
		{Name: "SameName", Repository: "a/x", TemplateURL: "https://raw.githubusercontent.com/a/tpl/main/x.xml"},
		{Name: "SameName", Repository: "b/x", TemplateURL: "https://raw.githubusercontent.com/b/tpl/main/x.xml", Deprecated: true},
	}, nil, nil)
	res, ok := f.Lookup("SameName", "", "https://raw.githubusercontent.com/b/tpl/main/x.xml")
	if !ok || !res.Deprecated {
		t.Fatalf("want the b/x entry via templateURL match, got %+v ok=%v", res, ok)
	}
}

func TestLookupAmbiguousUnresolvableIsInconclusive(t *testing.T) {
	f := feedFrom([]Entry{
		{Name: "SameName", Repository: "a/x"},
		{Name: "SameName", Repository: "b/x"},
	}, nil, nil)
	_, ok := f.Lookup("SameName", "docker.io/c/x", "")
	if ok {
		t.Fatal("no candidate repository matches, so the lookup must be inconclusive")
	}
}

func TestNormalizeRepoStripsAnyRegistryHost(t *testing.T) {
	cases := map[string]string{
		"docker.io/library/redis":                      "redis",
		"docker.io/coppit/handbrake":                   "coppit/handbrake",
		"ghcr.io/binhex/arch-teamspeak":                "binhex/arch-teamspeak",
		"binhex/arch-teamspeak":                        "binhex/arch-teamspeak",
		"quay.io/prometheus/prometheus":                "prometheus/prometheus",
		"ghcr.io/open-webui/open-webui:main":           "open-webui/open-webui",
		"docker.openhands.dev/openhands/openhands:1.7": "openhands/openhands",
		"redis:latest":                                 "redis",
	}
	for in, want := range cases {
		if got := normalizeRepo(in); got != want {
			t.Errorf("normalizeRepo(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLookupZeroNameMatchRescuedByRepoDespiteFeedTagSuffix(t *testing.T) {
	f := feedFrom([]Entry{
		{Name: "open-webui", Repository: "ghcr.io/open-webui/open-webui:main"},
	}, nil, nil)
	res, ok := f.Lookup("OpenWebUI", "ghcr.io/open-webui/open-webui", "")
	if !ok || !res.Listed {
		t.Fatalf("a feed Repository with a baked-in tag must still match the container's tag-less repo, got %+v ok=%v", res, ok)
	}
}

// A renamed container running the docker.io original of an image that CA
// lists under its ghcr.io mirror is still listed.
func TestLookupZeroNameMatchRescuedByRepo(t *testing.T) {
	f := feedFrom([]Entry{
		{Name: "binhex-teamspeak", Repository: "ghcr.io/binhex/arch-teamspeak"},
	}, nil, nil)
	res, ok := f.Lookup("TeamSpeak", "docker.io/binhex/arch-teamspeak", "")
	if !ok || !res.Listed {
		t.Fatalf("a renamed container must still resolve via its repository, got %+v ok=%v", res, ok)
	}
}

func TestLookupZeroNameMatchMultiInstanceRescuedByRepo(t *testing.T) {
	f := feedFrom([]Entry{
		{Name: "storj", Repository: "storjlabs/storagenode"},
	}, nil, nil)
	res, ok := f.Lookup("Storj-III", "docker.io/storjlabs/storagenode", "")
	if !ok || !res.Listed {
		t.Fatalf("a suffixed multi-instance container must still resolve via its repository, got %+v ok=%v", res, ok)
	}
}

func TestLookupZeroNameMatchRescuedByTemplateURL(t *testing.T) {
	f := feedFrom([]Entry{
		{Name: "some-canonical-name", TemplateURL: "https://raw.githubusercontent.com/a/tpl/main/x.xml"},
	}, nil, nil)
	res, ok := f.Lookup("MyRenamedApp", "", "https://raw.githubusercontent.com/a/tpl/main/x.xml")
	if !ok || !res.Listed {
		t.Fatalf("a renamed container with no repo signal must still resolve via its installed TemplateURL, got %+v ok=%v", res, ok)
	}
}

func TestLookupZeroNameMatchStillAbsentWhenRepoAlsoMisses(t *testing.T) {
	sibling := Entry{Name: "OtherApp", Repository: "x/y", TemplateURL: "https://raw.githubusercontent.com/x/tpl/main/other.xml"}
	prev := feedFrom([]Entry{sibling}, nil, nil)
	cur := feedFrom([]Entry{sibling}, nil, prev)
	res, ok := cur.Lookup("TrulyGoneApp", "x/gone-for-real", "https://raw.githubusercontent.com/x/tpl/main/gone.xml")
	if !ok || res.Listed {
		t.Fatalf("absent by name and repository from both crawls must be confirmed not-listed, got %+v ok=%v", res, ok)
	}
}

func TestLookupZeroNameMatchRepoPresentLastCrawlIsInconclusive(t *testing.T) {
	prev := feedFrom([]Entry{{Name: "flaky-name", Repository: "x/flaky"}}, nil, nil)
	cur := feedFrom([]Entry{{Name: "OtherApp", Repository: "x/y"}}, nil, prev)
	_, ok := cur.Lookup("RenamedFlakyApp", "x/flaky", "")
	if ok {
		t.Fatal("present last crawl by repository and absent in this one must be inconclusive")
	}
}

func TestTemplateRepoKey(t *testing.T) {
	cases := map[string]string{
		"https://raw.githubusercontent.com/Owner/Repo/main/dir/app.xml":        "github.com/owner/repo",
		"https://raw.githubusercontent.com/o/r/refs/heads/main/app.xml":        "github.com/o/r",
		"https://github.com/o/r/blob/master/untelegraf.xml":                    "github.com/o/r", // a blob URL some installs store as TemplateURL
		"https://github.com/o/r":                                               "github.com/o/r",
		"https://github.com/o/r.git":                                           "github.com/o/r",
		"https://www.github.com/o/r/":                                          "github.com/o/r",
		"http://raw.githubusercontent.com/o/r/main/a.xml?x=1#frag":             "github.com/o/r",
		"https://gitlab.com/yaya/unraid-templates/-/raw/main/yaya/frigate.xml": "gitlab.com/yaya/unraid-templates",
		"https://gitlab.com/group/sub/proj/-/raw/master/docker/unraid.xml":     "gitlab.com/group/sub/proj", // nested group
		"https://gitlab.com/owner/repo/raw/master/app.xml":                     "gitlab.com/owner/repo",     // pre-"/-/" raw URL
		"https://gitlab.com/group/sub/proj":                                    "gitlab.com/group/sub/proj", // a bare project URL, as the repositories list stores it
		"https://gitlab.com/group/sub/proj/":                                   "gitlab.com/group/sub/proj",
		"https://gitlab.com/owner/repo/blob/main/dir/app.xml":                  "gitlab.com/owner/repo",
		"https://gitlab.com/owner/repo.git":                                    "gitlab.com/owner/repo",
		"https://raw.githubusercontent.com/onlyowner":                          "",
		"https://git.example.org/me/app/raw/branch/main/app.xml":               "", // not a host CA crawls
		"https://gist.githubusercontent.com/me/abc123/raw/app.xml":             "",
		"ftp://github.com/o/r":                                                 "",
		"not a url":                                                            "",
		"":                                                                     "",
	}
	for in, want := range cases {
		got, ok := templateRepoKey(in)
		if want == "" {
			if ok {
				t.Errorf("templateRepoKey(%q) = %q, want no repository", in, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("templateRepoKey(%q) = %q,%v want %q", in, got, ok, want)
		}
	}
}

// realisticFeed has a repositories list plus apps that point into it.
const realisticFeed = `{
  "applist": [
    {"Name":"actual-server","Repository":"actualbudget/actual-server","TemplateURL":"https://raw.githubusercontent.com/hofq/docker-templates/main/actual-server.xml"},
    {"Name":"frigate","Repository":"ghcr.io/blakeblackshear/frigate","TemplateURL":"https://gitlab.com/yayitazale/unraid-templates/-/raw/main/yayitazale/frigate.xml"}
  ],
  "repositories": {
    "hofq's Repository": {"url":"https://github.com/hofq/docker-templates","bio":"x"},
    "Empty Repo":        {"url":"https://github.com/someone/emptied-repo"},
    "yayitazale":        {"url":"https://gitlab.com/yayitazale/unraid-templates"},
    "Nested":            {"url":"https://gitlab.com/group/sub/proj"}
  },
  "blacklisted": {"x/bad":"Repository no longer exists on dockerHub"},
  "last_updated_timestamp": 5
}`

func TestCrawlsTemplate(t *testing.T) {
	f := parseOne([]byte(realisticFeed))
	if f == nil {
		t.Fatal("realistic feed must parse")
	}
	cases := []struct {
		name, url string
		want      bool
	}{
		{"another template in a listed repo", "https://raw.githubusercontent.com/hofq/docker-templates/main/other-app.xml", true},
		{"repo listed by name, case differs", "https://raw.githubusercontent.com/HOFQ/Docker-Templates/main/a.xml", true},
		{"repo in the repositories list with no app left in the feed", "https://raw.githubusercontent.com/someone/emptied-repo/main/a.xml", true},
		{"gitlab repo", "https://gitlab.com/yayitazale/unraid-templates/-/raw/main/yayitazale/other.xml", true},
		{"nested gitlab project listed only in the repositories list", "https://gitlab.com/group/sub/proj/-/raw/main/app.xml", true},
		{"the user's own repo, never submitted to CA", "https://raw.githubusercontent.com/me/own-app/main/unraid/own-app.xml", false},
		{"a lookalike owner", "https://raw.githubusercontent.com/hofq/docker-templates-fork/main/a.xml", false},
		{"a host CA does not crawl", "https://git.example.org/hofq/docker-templates/raw/branch/main/a.xml", false},
		{"no TemplateURL at all", "", false},
	}
	for _, c := range cases {
		if got := f.CrawlsTemplate(c.url); got != c.want {
			t.Errorf("%s: CrawlsTemplate(%q) = %v, want %v", c.name, c.url, got, c.want)
		}
	}
}

// A reshaped repositories list costs only that list; the apps' own template
// URLs still mark their repositories as crawled.
func TestParseOneSurvivesReshapedRepositories(t *testing.T) {
	f := parseOne([]byte(`{"applist":[{"Name":"A","Repository":"x/a","TemplateURL":"https://raw.githubusercontent.com/hofq/docker-templates/main/a.xml"}],"repositories":["not","a","map"],"last_updated_timestamp":1}`))
	if f == nil {
		t.Fatal("a reshaped repositories field must not make the whole feed unparseable")
	}
	if !f.CrawlsTemplate("https://raw.githubusercontent.com/hofq/docker-templates/main/b.xml") {
		t.Error("the repository behind a listed app's TemplateURL must still count as crawled")
	}
	if res, ok := f.Lookup("A", "x/a", ""); !ok || !res.Listed {
		t.Errorf("a listed app must still resolve, got %+v ok=%v", res, ok)
	}
}

func TestRealisticFeedRemovedVersusNeverListed(t *testing.T) {
	prev := parseOne([]byte(realisticFeed))
	cur := parseOne([]byte(realisticFeed))
	cur.previous = prev

	res, ok := cur.Lookup("GoneApp", "docker.io/gone/app", "https://raw.githubusercontent.com/hofq/docker-templates/main/gone-app.xml")
	if !ok || res.Listed {
		t.Errorf("an app from a crawled repo, absent from both crawls, must read removed; got %+v ok=%v", res, ok)
	}
	if res, ok = cur.Lookup("OwnApp", "ghcr.io/me/own-app", "https://raw.githubusercontent.com/me/own-app/main/unraid/own-app.xml"); ok {
		t.Errorf("a user's own app must never get a verdict from the feed; got %+v", res)
	}
	cur.previous = nil
	if res, ok = cur.Lookup("GoneApp", "docker.io/gone/app", "https://raw.githubusercontent.com/hofq/docker-templates/main/gone-app.xml"); ok {
		t.Errorf("with no previous crawl an absence must stay inconclusive; got %+v", res)
	}
}

const miniFeedTS1 = `{"applist":[{"Name":"App","Repository":"x/app"}],"last_updated_timestamp":1}`
const miniFeedTS2 = `{"applist":[{"Name":"App","Repository":"x/app"},{"Name":"NewApp","Repository":"x/new"}],"last_updated_timestamp":2}`

func testServer(t *testing.T, feedBody string, ts string, fetchCalls *int) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/lastUpdated", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"last_updated_timestamp":` + ts + `}`))
	})
	mux.HandleFunc("/feed", func(w http.ResponseWriter, r *http.Request) {
		if fetchCalls != nil {
			*fetchCalls++
		}
		_, _ = w.Write([]byte(feedBody))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestFetcherLoadFetchesOnFirstCall(t *testing.T) {
	dir := t.TempDir()
	srv := testServer(t, miniFeedTS1, "1", nil)
	f := NewFetcher(dir)
	f.feedURL, f.lastUpdatedURL = srv.URL+"/feed", srv.URL+"/lastUpdated"

	feed, err := f.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := feed.Lookup("App", "x/app", ""); !ok {
		t.Fatal("freshly fetched feed should contain the seeded entry")
	}
	if _, err := os.Stat(filepath.Join(dir, cacheFile)); err != nil {
		t.Errorf("expected the feed to be cached to disk: %v", err)
	}
}

func TestFetcherLoadSkipsRefetchWhenTimestampUnchanged(t *testing.T) {
	dir := t.TempDir()
	var fullFetches int
	srv := testServer(t, miniFeedTS1, "1", &fullFetches)
	f := NewFetcher(dir)
	f.feedURL, f.lastUpdatedURL = srv.URL+"/feed", srv.URL+"/lastUpdated"

	if _, err := f.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fullFetches != 1 {
		t.Fatalf("want exactly 1 full-feed fetch across two Loads with an unchanged timestamp, got %d", fullFetches)
	}
}

func TestFetcherLoadRefetchesWhenTimestampChanges(t *testing.T) {
	dir := t.TempDir()
	mux := http.NewServeMux()
	ts := "1"
	body := miniFeedTS1
	mux.HandleFunc("/lastUpdated", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"last_updated_timestamp":` + ts + `}`))
	})
	mux.HandleFunc("/feed", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f := NewFetcher(dir)
	f.feedURL, f.lastUpdatedURL = srv.URL+"/feed", srv.URL+"/lastUpdated"

	if _, err := f.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	ts, body = "2", miniFeedTS2
	feed, err := f.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := feed.Lookup("NewApp", "x/new", ""); !ok {
		t.Fatal("second Load should have refetched and picked up the new entry")
	}
	if feed.previous == nil {
		t.Fatal("expected the prior crawl to be cached as .previous after a refetch")
	}
}

func TestFetcherLoadFallsBackToCacheOnFetchFailure(t *testing.T) {
	dir := t.TempDir()
	srv := testServer(t, miniFeedTS1, "1", nil)
	f := NewFetcher(dir)
	f.feedURL, f.lastUpdatedURL = srv.URL+"/feed", srv.URL+"/lastUpdated"
	if _, err := f.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	srv.Close()

	feed, err := f.Load(context.Background())
	if err != nil {
		t.Fatalf("a fetch failure with a cache on disk must degrade gracefully, not error: %v", err)
	}
	if _, ok := feed.Lookup("App", "x/app", ""); !ok {
		t.Fatal("fallback feed should still contain the previously cached entry")
	}
}

func TestFetcherLoadErrorsOnlyWhenNothingCachedAtAll(t *testing.T) {
	dir := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	f := NewFetcher(dir)
	f.feedURL, f.lastUpdatedURL = srv.URL+"/feed", srv.URL+"/lastUpdated"

	_, err := f.Load(context.Background())
	if err == nil {
		t.Fatal("want an error when the fetch failed and nothing was cached")
	}
	if !strings.Contains(err.Error(), "cafeed") {
		t.Errorf("error should be identifiable as coming from cafeed, got: %v", err)
	}
}

func TestLookupImageFindsAppFromMovedTemplateRepo(t *testing.T) {
	f := feedFrom([]Entry{{
		Name: "binhex-teamspeak", Repository: "ghcr.io/binhex/arch-teamspeak",
		TemplateURL: "https://raw.githubusercontent.com/binhex/templates/main/unraid/binhex/templates/teamspeak.xml",
	}}, nil, nil)
	res, found := f.LookupImage("TeamSpeak", "docker.io/binhex/arch-teamspeak")
	if !found || !res.Listed {
		t.Fatalf("an image CA lists under its new template repo must read as listed, got %+v found=%v", res, found)
	}
}

func TestLookupImagePrefersTheTemplateNamedLikeTheContainer(t *testing.T) {
	f := feedFrom([]Entry{
		{Name: "Plex-Other", Repository: "plexinc/pms-docker"},
		{Name: "Plex", Repository: "plexinc/pms-docker", Deprecated: true, ModeratorComment: "use the official one"},
	}, nil, nil)
	res, found := f.LookupImage("plex", "plexinc/pms-docker")
	if !found || !res.Deprecated || res.Note != "use the official one" {
		t.Fatalf("want the same-named template's deprecation, got %+v found=%v", res, found)
	}
}

func TestLookupImageListedInPreviousCrawlOnly(t *testing.T) {
	prev := feedFrom([]Entry{{Name: "A", Repository: "x/a"}}, nil, nil)
	cur := feedFrom([]Entry{{Name: "B", Repository: "x/b"}}, nil, prev)
	if res, found := cur.LookupImage("A", "x/a"); !found || !res.Listed {
		t.Fatalf("an image the previous crawl still had must not read as gone, got %+v found=%v", res, found)
	}
}

func TestLookupImageBlacklisted(t *testing.T) {
	f := feedFrom(nil, map[string]string{"oreandawe/storjshare-cli": "Deprecated by the author"}, nil)
	res, found := f.LookupImage("Storj", "oreandawe/storjshare-cli:latest")
	if !found || res.Listed || res.Note != "Deprecated by the author" {
		t.Fatalf("want a blacklisted image unlisted with its reason, got %+v found=%v", res, found)
	}
}

func TestLookupImageUnknownImageIsNotFound(t *testing.T) {
	prev := feedFrom([]Entry{{Name: "A", Repository: "x/a"}}, nil, nil)
	cur := feedFrom([]Entry{{Name: "A", Repository: "x/a"}}, nil, prev)
	if _, found := cur.LookupImage("TrialYard", "ghcr.io/junkerderprovinz/trialyard"); found {
		t.Fatal("an image neither crawl lists must not be found")
	}
	if _, found := cur.LookupImage("NoImage", ""); found {
		t.Fatal("a container without a repo must not be found")
	}
}

const pluginFeed = `{"applist":[
	{"Name":"ShipLog","Plugin":true,"PluginURL":"https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/plugin/unraid/shiplog.plg","Repository":"https://raw.githubusercontent.com/junkerderprovinz/shiplog/main/plugin/unraid/shiplog.plg"},
	{"Name":"ZFS Master","Plugin":true,"PluginURL":"https://raw.githubusercontent.com/IkerSaint/ZFS-Master-Unraid/main/zfs.master.plg","Deprecated":true,"ModeratorComment":"Advised to switch to ZFS-Master NG available in Apps"},
	{"Name":"Pulled","Plugin":true,"PluginURL":"https://raw.githubusercontent.com/someone/pulled/master/pulled.plg","Blacklist":true,"ModeratorComment":"Breaks the array start"},
	{"Name":"OpenCloud","Repository":"junkerderprovinz/opencloud"}
]}`

func TestLookupPluginFindsTheListingOfItsPlg(t *testing.T) {
	f := parseOne([]byte(pluginFeed))
	res, ok := f.LookupPlugin("http://raw.githubusercontent.com/JunkerDerProvinz/shiplog/main/plugin/unraid/shiplog.plg")
	if !ok || !res.Listed || res.Deprecated || res.Note != "" {
		t.Fatalf("want ShipLog listed and healthy, got %+v ok=%v", res, ok)
	}
}

func TestLookupPluginDeprecatedKeepsTheModeratorsWord(t *testing.T) {
	f := parseOne([]byte(pluginFeed))
	res, ok := f.LookupPlugin("https://raw.githubusercontent.com/IkerSaint/ZFS-Master-Unraid/main/zfs.master.plg")
	if !ok || !res.Listed || !res.Deprecated || res.Note != "Advised to switch to ZFS-Master NG available in Apps" {
		t.Fatalf("want ZFS Master deprecated with its note, got %+v ok=%v", res, ok)
	}
}

func TestLookupPluginBlacklistedIsRemovedWithItsReason(t *testing.T) {
	f := parseOne([]byte(pluginFeed))
	res, ok := f.LookupPlugin("https://raw.githubusercontent.com/someone/pulled/master/pulled.plg")
	if !ok || res.Listed || res.Note != "Breaks the array start" {
		t.Fatalf("want a blacklisted plugin removed with its reason, got %+v ok=%v", res, ok)
	}
}

// A plugin installed from its own URL is never listed, so an absent .plg says
// nothing about CA.
func TestLookupPluginAbsentIsInconclusive(t *testing.T) {
	f := parseOne([]byte(pluginFeed))
	for _, u := range []string{"https://example.org/mine.plg", ""} {
		if res, ok := f.LookupPlugin(u); ok {
			t.Errorf("%q: got %+v, want inconclusive", u, res)
		}
	}
}

func TestCacheReadsTheFeedTheFetcherKept(t *testing.T) {
	dir := t.TempDir()
	c := NewCache(dir)
	if _, ok := c.LookupPlugin("https://raw.githubusercontent.com/IkerSaint/ZFS-Master-Unraid/main/zfs.master.plg"); ok {
		t.Fatal("a cache without a feed file must be inconclusive")
	}
	if err := os.WriteFile(filepath.Join(dir, cacheFile), []byte(pluginFeed), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, ok := c.LookupPlugin("https://raw.githubusercontent.com/IkerSaint/ZFS-Master-Unraid/main/zfs.master.plg"); !ok || !res.Deprecated {
		t.Fatalf("want the kept feed read, got %+v ok=%v", res, ok)
	}
	later := strings.Replace(pluginFeed, `"Deprecated":true,`, "", 1)
	if err := os.WriteFile(filepath.Join(dir, cacheFile), []byte(later), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Minute)
	if err := os.Chtimes(filepath.Join(dir, cacheFile), future, future); err != nil {
		t.Fatal(err)
	}
	if res, ok := c.LookupPlugin("https://raw.githubusercontent.com/IkerSaint/ZFS-Master-Unraid/main/zfs.master.plg"); !ok || res.Deprecated {
		t.Fatalf("want the newer feed read, got %+v ok=%v", res, ok)
	}
}

const templateFeed = `{"applist":[
	{"Name":"Nextcloud","Repository":"someone/nextcloud","TemplateURL":"https://raw.githubusercontent.com/someone/templates/main/nextcloud.xml","Config":[
		{"value":"443","@attributes":{"Name":"Web UI","Type":"Port","Target":"443","Mode":"tcp"}},
		{"value":"","@attributes":{"Name":"Redis host","Type":"Variable","Target":"REDIS_HOST"}}
	]},
	{"Name":"Tiny","Repository":"someone/tiny","TemplateURL":"https://raw.githubusercontent.com/someone/templates/main/tiny.xml","Config":
		{"value":"/data","@attributes":{"Name":"Data","Type":"Path","Target":"/data"}}
	},
	{"Name":"Bare","Repository":"someone/bare","TemplateURL":"https://raw.githubusercontent.com/someone/templates/main/bare.xml"}
]}`

func TestCacheGivesTheOptionsOfTheTemplateCAListsAtAURL(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, cacheFile), []byte(templateFeed), 0o644); err != nil {
		t.Fatal(err)
	}
	c := NewCache(dir)
	opts, ok, _ := c.TemplateOptions("https://raw.githubusercontent.com/someone/templates/main/nextcloud.xml")
	want := []templates.Option{{Name: "Web UI", Type: "Port", Target: "443"}, {Name: "Redis host", Type: "Variable", Target: "REDIS_HOST"}}
	if !ok || !reflect.DeepEqual(opts, want) {
		t.Errorf("nextcloud = %+v ok=%v, want %+v", opts, ok, want)
	}
	opts, ok, _ = c.TemplateOptions("https://raw.githubusercontent.com/someone/templates/main/tiny.xml")
	if want := []templates.Option{{Name: "Data", Type: "Path", Target: "/data"}}; !ok || !reflect.DeepEqual(opts, want) {
		t.Errorf("a template with one option = %+v ok=%v, want %+v", opts, ok, want)
	}
	for _, u := range []string{"https://raw.githubusercontent.com/someone/templates/main/bare.xml", "https://example.org/mine.xml", ""} {
		if opts, ok, known := c.TemplateOptions(u); ok || !known {
			t.Errorf("%q gives %+v known=%v, want nothing listed", u, opts, known)
		}
	}
}

func TestCacheWithoutAFeedKnowsNoTemplate(t *testing.T) {
	if _, listed, known := NewCache(t.TempDir()).TemplateOptions("https://example.org/mine.xml"); listed || known {
		t.Errorf("listed=%v known=%v, want neither", listed, known)
	}
}

func TestCacheFindsATemplateWhoseBranchIsNamedDifferently(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, cacheFile), []byte(templateFeed), 0o644); err != nil {
		t.Fatal(err)
	}
	c := NewCache(dir)
	for _, u := range []string{
		"https://raw.githubusercontent.com/someone/templates/master/tiny.xml",
		"https://raw.githubusercontent.com/someone/templates/refs/heads/main/tiny.xml",
		"https://github.com/someone/templates/raw/main/tiny.xml",
		"https://raw.githubusercontent.com/someone/templates//tmp/GitHub/repositoryClone/someone/templates/tiny.xml",
	} {
		opts, ok, _ := c.TemplateOptions(u)
		if want := []templates.Option{{Name: "Data", Type: "Path", Target: "/data"}}; !ok || !reflect.DeepEqual(opts, want) {
			t.Errorf("%s = %+v ok=%v, want %+v", u, opts, ok, want)
		}
	}
	for _, u := range []string{
		"https://raw.githubusercontent.com/another/templates/main/tiny.xml",
		"https://raw.githubusercontent.com/someone/templates/main/old/tiny.xml",
	} {
		if opts, ok, _ := c.TemplateOptions(u); ok {
			t.Errorf("%s gives %+v, want nothing", u, opts)
		}
	}
}

func TestCachePrefersTheTemplateAtTheExactURL(t *testing.T) {
	const feed = `{"applist":[
		{"Name":"Tiny","TemplateURL":"https://raw.githubusercontent.com/someone/templates/main/tiny.xml","Config":{"@attributes":{"Name":"Main","Type":"Path","Target":"/main"}}},
		{"Name":"Tiny","TemplateURL":"https://raw.githubusercontent.com/someone/templates/beta/tiny.xml","Config":{"@attributes":{"Name":"Beta","Type":"Path","Target":"/beta"}}}
	]}`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, cacheFile), []byte(feed), 0o644); err != nil {
		t.Fatal(err)
	}
	c := NewCache(dir)
	for branch, want := range map[string]string{"main": "/main", "beta": "/beta"} {
		opts, ok, _ := c.TemplateOptions("https://raw.githubusercontent.com/someone/templates/" + branch + "/tiny.xml")
		if !ok || len(opts) != 1 || opts[0].Target != want {
			t.Errorf("branch %s = %+v ok=%v, want %s", branch, opts, ok, want)
		}
	}
}
