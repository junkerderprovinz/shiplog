package engine

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/junkerderprovinz/shiplog/internal/cafeed"
	"github.com/junkerderprovinz/shiplog/internal/model"
	"github.com/junkerderprovinz/shiplog/internal/resolver"
)

// fakeCAFeed answers every lookup with the same result. personal marks a
// template CA does not crawl, and lookups counts the lookups made anyway. image
// and imageFound answer LookupImage.
type fakeCAFeed struct {
	result     cafeed.Result
	ok         bool
	personal   bool
	lookups    *atomic.Int32
	image      cafeed.Result
	imageFound bool
}

func (f fakeCAFeed) Lookup(name, repo, templateURL string) (cafeed.Result, bool) {
	if f.lookups != nil {
		f.lookups.Add(1)
	}
	return f.result, f.ok
}

func (f fakeCAFeed) LookupImage(string, string) (cafeed.Result, bool) { return f.image, f.imageFound }

func (f fakeCAFeed) CrawlsTemplate(string) bool { return !f.personal }

// caCrawlsNoVerdict crawls every template but stays inconclusive, which leaves
// the template URL probe to confirm a removal.
func caCrawlsNoVerdict(context.Context) (caFeedLookuper, error) { return fakeCAFeed{}, nil }

type fakeCollector struct{ list []model.Container }

func (f fakeCollector) List(context.Context) ([]model.Container, error) { return f.list, nil }

type errCollector struct{}

func (errCollector) List(context.Context) ([]model.Container, error) {
	return nil, errors.New("socket down")
}

type resolveResult struct {
	tag, dig       string // newest tag and same-tag digest
	verTag, verDig string // newest semver tag and its digest
	err            error
}
type fakeResolver struct{ byRepo map[string]resolveResult }

func (f fakeResolver) Resolve(_ context.Context, repo, _, _ string) (string, string, string, string, error) {
	r, ok := f.byRepo[repo]
	if !ok {
		return "", "", "", "", errors.New("no such repo")
	}
	return r.tag, r.dig, r.verTag, r.verDig, r.err
}

// The fakes are called from concurrent workers, hence the mutexes.
type fakeChangelog struct {
	mu         sync.Mutex
	called     int
	raw        string
	entries    []model.ReleaseEntry
	deprecated bool
}

func (f *fakeChangelog) Get(_ context.Context, _ model.Container, from, to string) (*model.Changelog, bool) {
	f.mu.Lock()
	f.called++
	f.mu.Unlock()
	return &model.Changelog{FromTag: from, ToTag: to, Provider: "fake", Raw: f.raw, Entries: f.entries, Deprecated: f.deprecated}, true
}

type fakeNotifier struct {
	mu sync.Mutex
	n  int
}

func (f *fakeNotifier) Notify(context.Context, model.UpdateStatus) error {
	f.mu.Lock()
	f.n++
	f.mu.Unlock()
	return nil
}

func (f *fakeNotifier) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

type fakeStore struct {
	mu         sync.Mutex
	rows       map[string]model.UpdateStatus
	overrides  map[string]string
	suppressed map[string]bool
}

func (f *fakeStore) SourceOverrides() (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.overrides, nil
}

func (f *fakeStore) SuppressedUnmaintained() (map[string]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.suppressed, nil
}

func (f *fakeStore) Upsert(s model.UpdateStatus) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rows == nil {
		f.rows = map[string]model.UpdateStatus{}
	}
	f.rows[s.Container.ID] = s
	return nil
}

func (f *fakeStore) Delete(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.rows, id)
	return nil
}

func (f *fakeStore) Get(id string) (model.UpdateStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.rows[id]
	if !ok {
		return model.UpdateStatus{}, errors.New("not found")
	}
	return s, nil
}

func (f *fakeStore) List() ([]model.UpdateStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]model.UpdateStatus, 0, len(f.rows))
	for _, s := range f.rows {
		out = append(out, s)
	}
	return out, nil
}

func TestSweepFlagsUnmaintained(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "gone", Name: "GoneApp", Repo: "ghcr.io/x/gone", Tag: "1.0.0", Digest: "sha256:g", Managed: true},
		{ID: "rm", Name: "RemovedApp", Repo: "ghcr.io/x/removed", Tag: "1.0.0", Digest: "sha256:r", Managed: true},
		{ID: "fine", Name: "FineApp", Repo: "ghcr.io/x/fine", Tag: "1.0.0", Digest: "sha256:f", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/gone":    {err: resolver.ErrRepoNotFound},
		"ghcr.io/x/removed": {tag: "1.0.0", dig: "sha256:r"},
		"ghcr.io/x/fine":    {tag: "1.0.0", dig: "sha256:f"},
	}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string {
		return map[string]string{"removedapp": "http://ca/removed.xml", "fineapp": "http://ca/fine.xml"}
	}
	e.checkURL = func(_ context.Context, url string) int {
		if strings.Contains(url, "removed") {
			return 404
		}
		return 200
	}
	e.caFeed = caCrawlsNoVerdict
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if g := st.rows["gone"]; !g.Unmaintained || g.UnmaintainedReason != "Image no longer in the registry" {
		t.Fatalf("gone: want unmaintained/image gone, got %v/%q", g.Unmaintained, g.UnmaintainedReason)
	}
	if r := st.rows["rm"]; !r.Unmaintained || r.UnmaintainedReason != "Removed from Community Applications" {
		t.Fatalf("removed: want unmaintained/removed-from-CA, got %v/%q", r.Unmaintained, r.UnmaintainedReason)
	}
	if f := st.rows["fine"]; f.Unmaintained {
		t.Fatalf("fine: must not be unmaintained, got reason %q", f.UnmaintainedReason)
	}
}

// A dead raw template path counts only when the GitHub repo is gone as well.
func TestSweepGithubRawURLRotIsNotFlaggedUnmaintained(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "moved", Name: "MovedApp", Repo: "ghcr.io/x/moved", Tag: "1.0.0", Digest: "sha256:m", Managed: true},
		{ID: "gone", Name: "TrulyGoneApp", Repo: "ghcr.io/x/gone2", Tag: "1.0.0", Digest: "sha256:g", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/moved": {tag: "1.0.0", dig: "sha256:m"},
		"ghcr.io/x/gone2": {tag: "1.0.0", dig: "sha256:g"},
	}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string {
		return map[string]string{
			"movedapp":     "https://raw.githubusercontent.com/someowner/renamed-repo/main/app/app.xml",
			"trulygoneapp": "https://raw.githubusercontent.com/anotherowner/dead-repo/main/app/app.xml",
		}
	}
	e.checkURL = func(_ context.Context, url string) int {
		switch url {
		case "https://raw.githubusercontent.com/someowner/renamed-repo/main/app/app.xml":
			return 404
		case "https://github.com/someowner/renamed-repo":
			return 200
		case "https://raw.githubusercontent.com/anotherowner/dead-repo/main/app/app.xml":
			return 404
		case "https://github.com/anotherowner/dead-repo":
			return 404
		}
		t.Fatalf("unexpected checkURL call: %s", url)
		return 0
	}
	e.caFeed = caCrawlsNoVerdict
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if m := st.rows["moved"]; m.Unmaintained {
		t.Fatalf("moved: a dead raw path with a live repo must not be flagged unmaintained, got reason %q", m.UnmaintainedReason)
	}
	if g := st.rows["gone"]; !g.Unmaintained || g.UnmaintainedReason != "Removed from Community Applications" {
		t.Fatalf("gone: a dead raw path and a dead repo must be flagged, got %v/%q", g.Unmaintained, g.UnmaintainedReason)
	}
}

// Only a 404 or 410 on the repo page confirms the removal; a rate limit, a
// server error or a failed request proves nothing.
func TestSweepAmbiguousCorroborationIsNotFlaggedUnmaintained(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "limited", Name: "RateLimitedApp", Repo: "ghcr.io/x/limited", Tag: "1.0.0", Digest: "sha256:l", Managed: true},
		{ID: "erred", Name: "ErroredApp", Repo: "ghcr.io/x/erred", Tag: "1.0.0", Digest: "sha256:e", Managed: true},
		{ID: "failed", Name: "FailedProbeApp", Repo: "ghcr.io/x/failed", Tag: "1.0.0", Digest: "sha256:f", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/limited": {tag: "1.0.0", dig: "sha256:l"},
		"ghcr.io/x/erred":   {tag: "1.0.0", dig: "sha256:e"},
		"ghcr.io/x/failed":  {tag: "1.0.0", dig: "sha256:f"},
	}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string {
		return map[string]string{
			"ratelimitedapp": "https://raw.githubusercontent.com/owner/limited/main/app.xml",
			"erroredapp":     "https://raw.githubusercontent.com/owner/erred/main/app.xml",
			"failedprobeapp": "https://raw.githubusercontent.com/owner/failed/main/app.xml",
		}
	}
	e.checkURL = func(_ context.Context, url string) int {
		switch url {
		case "https://raw.githubusercontent.com/owner/limited/main/app.xml":
			return 404
		case "https://github.com/owner/limited":
			return 429
		case "https://raw.githubusercontent.com/owner/erred/main/app.xml":
			return 404
		case "https://github.com/owner/erred":
			return 503
		case "https://raw.githubusercontent.com/owner/failed/main/app.xml":
			return 404
		case "https://github.com/owner/failed":
			return 0
		}
		t.Fatalf("unexpected checkURL call: %s", url)
		return 0
	}
	e.caFeed = caCrawlsNoVerdict
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	for id, label := range map[string]string{"limited": "rate-limited", "erred": "server-error", "failed": "failed-request"} {
		if r := st.rows[id]; r.Unmaintained {
			t.Fatalf("%s (%s): an inconclusive corroboration probe must not flag unmaintained, got reason %q", id, label, r.UnmaintainedReason)
		}
	}
}

// A suppression also silences the archived-repo and registry-gone signals,
// which have no other way out.
func TestSweepSuppressedUnmaintainedSilencesEveryTrigger(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "gone", Name: "GoneApp", Repo: "ghcr.io/x/gone-suppressed", Tag: "1.0.0", Digest: "sha256:g", Managed: true},
		{ID: "arch", Name: "ArchApp", Repo: "ghcr.io/x/arch-suppressed", Tag: "1.0.0", Digest: "sha256:a", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/gone-suppressed": {err: resolver.ErrRepoNotFound},
		"ghcr.io/x/arch-suppressed": {tag: "1.0.0", dig: "sha256:a"},
	}}
	st := &fakeStore{suppressed: map[string]bool{
		"ghcr.io/x/gone-suppressed": true,
		"ghcr.io/x/arch-suppressed": true,
	}}
	e := New(col, res, &fakeChangelog{deprecated: true}, st, time.Hour)
	e.templateURLs = func() map[string]string { return nil }
	e.checkURL = func(context.Context, string) int { return 200 }
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if g := st.rows["gone"]; g.Unmaintained {
		t.Fatalf("gone: suppressed registry-404 must not flag unmaintained, got reason %q", g.UnmaintainedReason)
	}
	if a := st.rows["arch"]; a.Unmaintained {
		t.Fatalf("arch: suppressed archived-repo must not flag unmaintained, got reason %q", a.UnmaintainedReason)
	}
}

// An archived source repo flags the container even while its image and
// template still exist.
func TestSweepFlagsArchivedRepo(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "arch", Name: "ArchApp", Repo: "ghcr.io/x/arch", Tag: "1.0.0", Digest: "sha256:a", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"ghcr.io/x/arch": {tag: "1.0.0", dig: "sha256:a"}}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{deprecated: true}, st, time.Hour)
	e.templateURLs = func() map[string]string { return nil }
	e.checkURL = func(context.Context, string) int { return 200 }
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if a := st.rows["arch"]; !a.Unmaintained || a.UnmaintainedReason != "Source repository archived" {
		t.Fatalf("arch: want unmaintained/archived, got %v/%q", a.Unmaintained, a.UnmaintainedReason)
	}
}

// The feed catches an app pulled from CA whose template file still exists.
func TestSweepFlagsUnmaintainedViaCAFeedAbsent(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "gone", Name: "GoneApp", Repo: "ghcr.io/x/gone3", Tag: "1.0.0", Digest: "sha256:g", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"ghcr.io/x/gone3": {tag: "1.0.0", dig: "sha256:g"}}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string {
		return map[string]string{"goneapp": "https://raw.githubusercontent.com/x/gone/main/app.xml"}
	}
	e.checkURL = func(context.Context, string) int { return 200 }
	e.caFeed = func(context.Context) (caFeedLookuper, error) {
		return fakeCAFeed{ok: true, result: cafeed.Result{Listed: false}}, nil
	}
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if g := st.rows["gone"]; !g.Unmaintained || g.UnmaintainedReason != "Removed from Community Applications" {
		t.Fatalf("want unmaintained/removed-from-CA via feed, got %v/%q", g.Unmaintained, g.UnmaintainedReason)
	}
}

// A feed that still lists the app wins over a dead template URL left behind by
// a moved repo.
func TestSweepCAFeedOverridesStaleRawURLProxy(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "moved2", Name: "OpenHands", Repo: "docker.openhands.dev/openhands/openhands", Tag: "1.7", Digest: "sha256:o", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"docker.openhands.dev/openhands/openhands": {tag: "1.7", dig: "sha256:o"}}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string {
		return map[string]string{"openhands": "https://raw.githubusercontent.com/junkerderprovinz/openhands/main/templates/openhands.xml"}
	}
	rawURLChecked := false
	e.checkURL = func(_ context.Context, url string) int {
		rawURLChecked = true
		return 404
	}
	e.caFeed = func(context.Context) (caFeedLookuper, error) {
		return fakeCAFeed{ok: true, result: cafeed.Result{Listed: true}}, nil
	}
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if m := st.rows["moved2"]; m.Unmaintained {
		t.Fatalf("a stale raw template URL must not override a feed confirming the app is still listed, got reason %q", m.UnmaintainedReason)
	}
	if rawURLChecked {
		t.Error("the raw-URL probe must not run once the feed gave a conclusive answer")
	}
}

// An app from a hand-authored template never came from CA, so its absence from
// the feed means nothing.
func TestSweepPersonalTemplateIsNotFlaggedUnmaintained(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "own", Name: "MyOwnApp", Repo: "ghcr.io/x/ownapp", Tag: "1.0.0", Digest: "sha256:p", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"ghcr.io/x/ownapp": {tag: "1.0.0", dig: "sha256:p"}}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string {
		return map[string]string{"myownapp": ""}
	}
	e.checkURL = func(context.Context, string) int { return 404 }
	e.caFeed = func(context.Context) (caFeedLookuper, error) {
		return fakeCAFeed{ok: true, result: cafeed.Result{Listed: false}}, nil
	}
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if g := st.rows["own"]; g.Unmaintained {
		t.Fatalf("personal-template app wrongly flagged unmaintained: %q", g.UnmaintainedReason)
	}
}

// A source override marks the app as the user's own, whose template URL may
// point into a private repo that 404s publicly.
func TestSweepSourceOverrideExemptsFromUnmaintained(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "mine", Name: "Stashify", Repo: "ghcr.io/x/stashify", Tag: "1.0.0", Digest: "sha256:s", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"ghcr.io/x/stashify": {tag: "1.0.0", dig: "sha256:s"}}}
	st := &fakeStore{overrides: map[string]string{"ghcr.io/x/stashify": "https://github.com/x/stashify"}}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string {
		return map[string]string{"stashify": "https://raw.githubusercontent.com/x/stashify/main/unraid/stashify.xml"}
	}
	e.checkURL = func(context.Context, string) int { return 404 }
	e.caFeed = func(context.Context) (caFeedLookuper, error) {
		return fakeCAFeed{ok: true, result: cafeed.Result{Listed: false}}, nil
	}
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if g := st.rows["mine"]; g.Unmaintained {
		t.Fatalf("override-sourced app wrongly flagged unmaintained: %q", g.UnmaintainedReason)
	}
}

// The user's own apps have a template URL into their own repository, public or
// private, and no source override. A lookup by name may even hit an unrelated,
// deprecated CA app; none of it is a verdict about these apps.
func TestSweepOwnAppWithTemplateURLIsNeverFlaggedByCA(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "pub", Name: "OwnPublic", Repo: "ghcr.io/me/own-public", Tag: "latest", Digest: "sha256:a", Managed: true},
		{ID: "priv", Name: "OwnPrivate", Repo: "ghcr.io/me/own-private", Tag: "latest", Digest: "sha256:b", Managed: true},
		{ID: "dup", Name: "SharesNameWithCAApp", Repo: "ghcr.io/me/shares-name", Tag: "latest", Digest: "sha256:c", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/me/own-public":  {tag: "latest", dig: "sha256:a"},
		"ghcr.io/me/own-private": {tag: "latest", dig: "sha256:b"},
		"ghcr.io/me/shares-name": {tag: "latest", dig: "sha256:c"},
	}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string {
		return map[string]string{
			"ownpublic":           "https://raw.githubusercontent.com/me/own-public/main/unraid/own-public.xml",
			"ownprivate":          "https://raw.githubusercontent.com/me/own-private/main/unraid/own-private.xml",
			"sharesnamewithcaapp": "https://raw.githubusercontent.com/me/shares-name/main/unraid/x.xml",
		}
	}
	var probes atomic.Int32
	e.checkURL = func(context.Context, string) int { probes.Add(1); return 404 } // private repo: raw URL and repo page both 404
	e.repoStatus = func(context.Context, string) int { return 404 }              // private, not moved
	var lookups atomic.Int32
	e.caFeed = func(context.Context) (caFeedLookuper, error) {
		// What a lookup would answer if asked: not listed, with a deprecated
		// namesake's note.
		return fakeCAFeed{personal: true, ok: true, lookups: &lookups,
			result: cafeed.Result{Listed: false, Deprecated: true, Note: "an unrelated CA app with the same name"}}, nil
	}
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	for id, row := range st.rows {
		if row.Unmaintained || row.CADeprecated {
			t.Errorf("%s: an app whose template CA does not crawl must never get a CA verdict, got unmaintained=%v (%q) deprecated=%v",
				id, row.Unmaintained, row.UnmaintainedReason, row.CADeprecated)
		}
	}
	if n := lookups.Load(); n != 0 {
		t.Errorf("the feed was asked for a verdict %d times about apps it does not carry; want 0", n)
	}
	if n := probes.Load(); n != 0 {
		t.Errorf("the raw-URL probe ran %d times for templates CA does not crawl; want 0", n)
	}
}

// A stored "Removed from Community Applications" on the user's own app clears
// on the next sweep without an alert.
func TestSweepClearsStoredFalseCAFlagOnOwnApp(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "own", Name: "OwnApp", Repo: "ghcr.io/me/own-app", Tag: "latest", Digest: "sha256:a", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"ghcr.io/me/own-app": {tag: "latest", dig: "sha256:a"}}}
	st := &fakeStore{rows: map[string]model.UpdateStatus{
		"own": {
			Container: model.Container{ID: "own", Name: "OwnApp", Digest: "sha256:a"}, Kind: model.KindNone, RunningVersion: "1.0.0",
			Unmaintained: true, UnmaintainedReason: "Removed from Community Applications",
		},
	}}
	nf := &fakeNotifier{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour).WithNotifier(nf)
	e.templateURLs = func() map[string]string {
		return map[string]string{"ownapp": "https://raw.githubusercontent.com/me/own-app/main/unraid/own-app.xml"}
	}
	e.checkURL = func(context.Context, string) int { return 200 }
	e.repoStatus = func(context.Context, string) int { return 200 }
	e.caFeed = func(context.Context) (caFeedLookuper, error) {
		return fakeCAFeed{personal: true, ok: true, result: cafeed.Result{Listed: false}}, nil
	}
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if row := st.rows["own"]; row.Unmaintained || row.UnmaintainedReason != "" {
		t.Fatalf("the stored false flag must clear on the next sweep, got %v/%q", row.Unmaintained, row.UnmaintainedReason)
	}
	if nf.count() != 0 {
		t.Errorf("clearing a flag must not notify, got %d", nf.count())
	}
}

// Without a feed nothing shows the app came from CA, and the template URL probe
// alone cannot tell a deleted repository from a private one.
func TestSweepNoCAFeedMakesNoCAClaim(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "x", Name: "SomeApp", Repo: "ghcr.io/x/some", Tag: "1.0.0", Digest: "sha256:s", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"ghcr.io/x/some": {tag: "1.0.0", dig: "sha256:s"}}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string {
		return map[string]string{"someapp": "https://raw.githubusercontent.com/x/private-repo/main/app.xml"}
	}
	var probes atomic.Int32
	e.checkURL = func(context.Context, string) int { probes.Add(1); return 404 }
	e.caFeed = func(context.Context) (caFeedLookuper, error) { return nil, errors.New("offline, nothing cached") }
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if row := st.rows["x"]; row.Unmaintained {
		t.Fatalf("no feed, no claim: got unmaintained %q", row.UnmaintainedReason)
	}
	if n := probes.Load(); n != 0 {
		t.Errorf("the raw-URL probe ran %d times with no feed to establish CA origin; want 0", n)
	}
}

func TestSweepFileOverrideSetsChangelogFileAndKeepsLabel(t *testing.T) {
	const file = "https://raw.githubusercontent.com/domoticz/domoticz/development/History.txt"
	col := fakeCollector{list: []model.Container{
		{ID: "dz", Name: "Domoticz", Repo: "domoticz/domoticz", Tag: "latest", Digest: "sha256:a", Source: "https://github.com/x/label"},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"domoticz/domoticz": {tag: "latest", dig: "sha256:a"}}}
	st := &fakeStore{overrides: map[string]string{"domoticz/domoticz": file}}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	c := st.rows["dz"].Container
	if c.ChangelogFile != file || c.Source != "https://github.com/x/label" {
		t.Fatalf("changelog file %q, source %q", c.ChangelogFile, c.Source)
	}
}

func TestSweepFlagsUnmaintainedViaCAFeedBlacklisted(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "bl", Name: "BadApp", Repo: "x/bad", Tag: "1.0.0", Digest: "sha256:b", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"x/bad": {tag: "1.0.0", dig: "sha256:b"}}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string {
		return map[string]string{"badapp": "https://raw.githubusercontent.com/x/bad/main/badapp.xml"}
	}
	e.checkURL = func(context.Context, string) int { return 200 }
	e.caFeed = func(context.Context) (caFeedLookuper, error) {
		return fakeCAFeed{ok: true, result: cafeed.Result{Listed: false, Note: "Repository no longer exists on dockerHub"}}, nil
	}
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	want := "Removed from Community Applications: Repository no longer exists on dockerHub"
	if b := st.rows["bl"]; !b.Unmaintained || b.UnmaintainedReason != want {
		t.Fatalf("want unmaintained/%q, got %v/%q", want, b.Unmaintained, b.UnmaintainedReason)
	}
}

// A demoted app is still listed and updated, so it is not unmaintained.
func TestSweepFlagsCADeprecatedWithoutUnmaintained(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "dep", Name: "HandBrake", Repo: "coppit/handbrake", Tag: "1.0.0", Digest: "sha256:h", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"coppit/handbrake": {tag: "1.0.0", dig: "sha256:h"}}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string {
		return map[string]string{"handbrake": "https://raw.githubusercontent.com/coppit/handbrake/main/handbrake.xml"}
	}
	e.checkURL = func(context.Context, string) int { return 200 }
	e.caFeed = func(context.Context) (caFeedLookuper, error) {
		return fakeCAFeed{ok: true, result: cafeed.Result{Listed: true, Deprecated: true, Note: "A better supported and more up to date app is available from DJoss"}}, nil
	}
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	d := st.rows["dep"]
	if d.Unmaintained {
		t.Fatalf("a deprecated but listed app must not be Unmaintained, got reason %q", d.UnmaintainedReason)
	}
	if !d.CADeprecated || d.CADeprecatedNote == "" {
		t.Fatalf("want CADeprecated with a note, got %v/%q", d.CADeprecated, d.CADeprecatedNote)
	}
}

func TestSweepCAFeedInconclusiveLeavesContainerAlone(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "inc", Name: "MaybeApp", Repo: "x/maybe", Tag: "1.0.0", Digest: "sha256:m", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"x/maybe": {tag: "1.0.0", dig: "sha256:m"}}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string { return nil }
	e.checkURL = func(context.Context, string) int { return 200 }
	e.caFeed = func(context.Context) (caFeedLookuper, error) { return fakeCAFeed{ok: false}, nil }
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if m := st.rows["inc"]; m.Unmaintained || m.CADeprecated {
		t.Fatalf("inconclusive feed lookup must not flag anything, got unmaintained=%v ca_deprecated=%v", m.Unmaintained, m.CADeprecated)
	}
}

// An archived repo wins over a demotion in the feed.
func TestSweepCAFeedNotConsultedWhenAlreadyFlagged(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "arch2", Name: "ArchApp2", Repo: "ghcr.io/x/arch2", Tag: "1.0.0", Digest: "sha256:a", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"ghcr.io/x/arch2": {tag: "1.0.0", dig: "sha256:a"}}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{deprecated: true}, st, time.Hour)
	e.templateURLs = func() map[string]string { return nil }
	e.checkURL = func(context.Context, string) int { return 200 }
	e.caFeed = func(context.Context) (caFeedLookuper, error) {
		return fakeCAFeed{ok: true, result: cafeed.Result{Listed: true, Deprecated: true}}, nil
	}
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if a := st.rows["arch2"]; !a.Unmaintained || a.UnmaintainedReason != "Source repository archived" {
		t.Fatalf("archived signal should win, got %v/%q", a.Unmaintained, a.UnmaintainedReason)
	}
	if st.rows["arch2"].CADeprecated {
		t.Fatal("CADeprecated must not be set once Unmaintained is already true via another signal")
	}
}

func TestSweepCAFeedLoadErrorDoesNotPanic(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "ok", Name: "FineApp", Repo: "ghcr.io/x/fine2", Tag: "1.0.0", Digest: "sha256:f", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"ghcr.io/x/fine2": {tag: "1.0.0", dig: "sha256:f"}}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.templateURLs = func() map[string]string { return nil }
	e.checkURL = func(context.Context, string) int { return 200 }
	e.caFeed = func(context.Context) (caFeedLookuper, error) { return nil, errors.New("network down") }
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if f := st.rows["ok"]; f.Unmaintained || f.CADeprecated {
		t.Fatalf("a caFeed load error must leave the container unflagged, got unmaintained=%v ca_deprecated=%v", f.Unmaintained, f.CADeprecated)
	}
}

func TestUnmaintainedNotifiesOnce(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "rm", Name: "RemovedApp", Repo: "ghcr.io/x/removed", Tag: "1.0.0", Digest: "sha256:r", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{"ghcr.io/x/removed": {tag: "1.0.0", dig: "sha256:r"}}}
	st := &fakeStore{rows: map[string]model.UpdateStatus{
		"rm": {Container: model.Container{ID: "rm", Name: "RemovedApp", Digest: "sha256:r"}, Kind: model.KindNone, RunningVersion: "1.0.0"},
	}}
	nf := &fakeNotifier{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour).WithNotifier(nf)
	e.templateURLs = func() map[string]string { return map[string]string{"removedapp": "http://ca/removed.xml"} }
	e.checkURL = func(context.Context, string) int { return 404 }
	e.caFeed = caCrawlsNoVerdict

	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep 1: %v", err)
	}
	if nf.count() != 1 {
		t.Fatalf("first flip must notify once, got %d", nf.count())
	}
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep 2: %v", err)
	}
	if nf.count() != 1 {
		t.Fatalf("already-unmaintained must not re-notify, got %d", nf.count())
	}
}

func TestSweepClassifiesAndCapturesPerContainerErrors(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "a", Name: "immich", Repo: "ghcr.io/x/immich", Tag: "latest", Digest: "sha256:o", ImageVersion: "1.2.0", Source: "https://github.com/x/immich"},
		{ID: "b", Name: "redis", Repo: "docker.io/library/redis", Tag: "7.2.0", Digest: "sha256:r"},
		{ID: "c", Name: "caddy", Repo: "docker.io/library/caddy", Tag: "2.7.0", Digest: "sha256:c", Source: "https://github.com/caddyserver/caddy"},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/immich":        {tag: "latest", dig: "sha256:n", verTag: "1.4.0", verDig: "sha256:n"},
		"docker.io/library/redis": {err: errors.New("registry timeout")},
		"docker.io/library/caddy": {tag: "2.7.0", dig: "sha256:c"},
	}}
	cl := &fakeChangelog{}
	st := &fakeStore{}
	e := New(col, res, cl, st, time.Hour)

	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep returned: %v", err)
	}

	immich := st.rows["a"]
	if immich.Kind != model.KindMinor || immich.Risk != model.RiskMedium {
		t.Fatalf("immich: want minor/medium, got %s/%s", immich.Kind, immich.Risk)
	}
	if immich.Changelog == nil || immich.Changelog.ToTag != "1.4.0" {
		t.Fatalf("immich: expected a changelog up to 1.4.0, got %+v", immich.Changelog)
	}
	// redis fails to resolve and never reaches the changelog step.
	if cl.called != 2 {
		t.Fatalf("changelog should be fetched for each resolved container, got %d", cl.called)
	}

	caddy := st.rows["c"]
	if caddy.HasUpdate() {
		t.Errorf("caddy: expected up-to-date (no update), got kind %s", caddy.Kind)
	}
	if caddy.Changelog == nil {
		t.Error("caddy: expected a changelog even when up to date")
	}

	redis := st.rows["b"]
	if redis.Error == "" {
		t.Fatal("redis: resolver error must be captured in the row")
	}
	if redis.Risk != model.RiskUnknown {
		t.Fatalf("redis: failed lookup should be unknown risk, got %s", redis.Risk)
	}
}

// A rolling tag that serves a newly released version raises the alarm on that
// release's notes, even though the running version is unknown.
func TestSweepEscalatesBreakingChangelogToCritical(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "im", Name: "immich", Repo: "ghcr.io/x/immich", Tag: "latest", Digest: "sha256:old", Source: "https://github.com/x/immich"},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/immich": {tag: "latest", dig: "sha256:new", verTag: "v2.0.0", verDig: "sha256:new"},
	}}
	cl := &fakeChangelog{entries: []model.ReleaseEntry{
		{Tag: "v2.0.0", Body: "## Breaking change\nWe removed support for pgvecto.rs. You must migrate to VectorChord before updating."},
	}}
	st := &fakeStore{}
	e := New(col, res, cl, st, time.Hour)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	row := st.rows["im"]
	if row.Risk != model.RiskCritical {
		t.Fatalf("breaking changelog must escalate to critical, got risk=%s reason=%q", row.Risk, row.RiskReason)
	}
	if !strings.Contains(row.RiskReason, "breaking change") {
		t.Errorf("reason should explain the escalation, got %q", row.RiskReason)
	}
	if row.Kind != model.KindDigest {
		t.Errorf("kind = %s, want digest (escalation must not rewrite the kind)", row.Kind)
	}
}

func TestSweepUnknownRunningVersionStaysLowRisk(t *testing.T) {
	oldBreaking := []model.ReleaseEntry{
		{Tag: "v6.1.0", Body: "Bug fixes."},
		{Tag: "v4.0.0", Body: "This is a breaking change to the crypto model."},
	}
	cases := []struct {
		name    string
		res     resolveResult
		entries []model.ReleaseEntry
	}{
		{
			"rolling tag moved, the version tag serves another image",
			resolveResult{tag: "latest", dig: "sha256:rebuilt", verTag: "v6.1.0", verDig: "sha256:release"},
			oldBreaking,
		},
		{
			"rolling tag moved, the registry has no version tags",
			resolveResult{tag: "latest", dig: "sha256:rebuilt"},
			oldBreaking,
		},
		{
			"rolling tag serves a release, only an older one is breaking",
			resolveResult{tag: "latest", dig: "sha256:new", verTag: "v6.1.0", verDig: "sha256:new"},
			oldBreaking,
		},
		{
			"rolling tag serves a version without release notes",
			resolveResult{tag: "latest", dig: "sha256:new", verTag: "v6.2.0", verDig: "sha256:new"},
			oldBreaking,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			col := fakeCollector{list: []model.Container{
				{ID: "fd", Name: "featherdrop", Repo: "docker.io/x/featherdrop", Tag: "latest", Digest: "sha256:old"},
			}}
			res := fakeResolver{byRepo: map[string]resolveResult{"docker.io/x/featherdrop": c.res}}
			st := &fakeStore{}
			if err := New(col, res, &fakeChangelog{raw: "Bug fixes.", entries: c.entries}, st, time.Hour).Sweep(context.Background()); err != nil {
				t.Fatal(err)
			}
			if row := st.rows["fd"]; row.Kind != model.KindDigest || row.Risk != model.RiskLow {
				t.Fatalf("want a low-risk digest move, got kind=%s risk=%s reason=%q", row.Kind, row.Risk, row.RiskReason)
			}
		})
	}
}

func TestSweepBenignChangelogKeepsVersionRisk(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "a", Name: "immich", Repo: "ghcr.io/x/immich", Tag: "latest", Digest: "sha256:o", ImageVersion: "1.2.0", Source: "https://github.com/x/immich"},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/immich": {tag: "latest", dig: "sha256:n", verTag: "1.3.0", verDig: "sha256:n"},
	}}
	cl := &fakeChangelog{entries: []model.ReleaseEntry{
		{Tag: "v1.3.0", Body: "Quality of life improvements and another round of bug fixes."},
	}}
	st := &fakeStore{}
	e := New(col, res, cl, st, time.Hour)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if row := st.rows["a"]; row.Risk != model.RiskMedium {
		t.Fatalf("benign minor bump must stay medium, got %s (%q)", row.Risk, row.RiskReason)
	}
}

func TestSweepIgnoreUnmanagedFiltersThirdParty(t *testing.T) {
	mk := func() fakeCollector {
		return fakeCollector{list: []model.Container{
			{ID: "u", Name: "krusader", Repo: "ghcr.io/x/krusader", Tag: "1.0.0", Digest: "sha256:k", Managed: true},
			{ID: "t", Name: "compose-app", Repo: "docker.io/library/nginx", Tag: "1.27.0", Digest: "sha256:n", Managed: false},
		}}
	}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/krusader":      {tag: "1.1.0", dig: "sha256:kn"},
		"docker.io/library/nginx": {tag: "1.28.0", dig: "sha256:nn"},
	}}

	stOff := &fakeStore{}
	if err := New(mk(), res, &fakeChangelog{}, stOff, time.Hour).Sweep(context.Background()); err != nil {
		t.Fatalf("sweep (off) returned: %v", err)
	}
	if _, ok := stOff.rows["u"]; !ok {
		t.Error("off: managed container must be tracked")
	}
	if _, ok := stOff.rows["t"]; !ok {
		t.Error("off: third-party container must be tracked when the filter is off")
	}

	stOn := &fakeStore{rows: map[string]model.UpdateStatus{
		"t": {Container: model.Container{ID: "t", Name: "compose-app"}},
	}}
	e := New(mk(), res, &fakeChangelog{}, stOn, time.Hour).WithIgnoreUnmanaged(true)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep (on) returned: %v", err)
	}
	if _, ok := stOn.rows["u"]; !ok {
		t.Error("on: managed container must still be tracked")
	}
	if _, ok := stOn.rows["t"]; ok {
		t.Error("on: third-party container must be dropped and its prior row deleted")
	}
}

func TestSweepRollingTagUsesVersionDeltaForRisk(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "oc", Name: "opencloud", Repo: "ghcr.io/o/opencloud", Tag: "latest", Digest: "sha256:run", ImageVersion: "7.1.0"},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/o/opencloud": {tag: "latest", dig: "sha256:new", verTag: "7.2.0", verDig: "sha256:new"},
	}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	oc := st.rows["oc"]
	if oc.Kind != model.KindMinor || oc.Risk != model.RiskMedium {
		t.Fatalf("rolling tag with version jump: want minor/medium, got %s/%s", oc.Kind, oc.Risk)
	}
	if oc.RunningVersion != "7.1.0" {
		t.Fatalf("running version: want 7.1.0 (from image label), got %q", oc.RunningVersion)
	}
}

func TestDecideRunningVersion(t *testing.T) {
	const (
		dRun = "sha256:running"
		dNew = "sha256:newver"
	)
	cases := []struct {
		name            string
		c               model.Container
		newestVerTag    string
		newestVerDigest string
		prior           model.UpdateStatus
		hasPrior        bool
		want            string
	}{
		{
			name: "pinned version tag is the running version",
			c:    model.Container{Tag: "1.7.0", Digest: dRun},
			want: "1.7.0",
		},
		{
			name:            "pinned tag wins even with a prior memory",
			c:               model.Container{Tag: "2.1.0", Digest: dRun},
			prior:           model.UpdateStatus{RunningVersion: "9.9.9"},
			hasPrior:        true,
			newestVerTag:    "2.2.0",
			newestVerDigest: dNew,
			want:            "2.1.0",
		},
		{
			name:            "latest proven to be newest by matching digest",
			c:               model.Container{Tag: "latest", Digest: dNew},
			newestVerTag:    "1.8.0",
			newestVerDigest: dNew,
			want:            "1.8.0",
		},
		{
			name:            "latest unchanged carries the remembered version forward",
			c:               model.Container{Tag: "latest", Digest: dRun},
			newestVerTag:    "1.9.0",
			newestVerDigest: dNew,
			prior:           model.UpdateStatus{Container: model.Container{Digest: dRun}, RunningVersion: "1.7.0"},
			hasPrior:        true,
			want:            "1.7.0",
		},
		{
			name:            "latest lagging a newer published tag is not mislabeled",
			c:               model.Container{Tag: "latest", Digest: dRun},
			newestVerTag:    "2.0.0",
			newestVerDigest: dNew,
			want:            "",
		},
		{
			name:            "first sight of an out-of-date latest is unknown",
			c:               model.Container{Tag: "latest", Digest: dRun},
			newestVerTag:    "1.8.0",
			newestVerDigest: dNew,
			want:            "",
		},
		{
			name:            "repo without semver tags stays unknown",
			c:               model.Container{Tag: "latest", Digest: dRun},
			newestVerTag:    "",
			newestVerDigest: "",
			want:            "",
		},
		{
			name:            "image label version shows immediately for an unproven latest",
			c:               model.Container{Tag: "latest", Digest: dRun, ImageVersion: "2.7.2"},
			newestVerTag:    "2.8.0",
			newestVerDigest: dNew,
			want:            "2.7.2",
		},
		{
			name:            "digest proof outranks the image label",
			c:               model.Container{Tag: "latest", Digest: dNew, ImageVersion: "1.0.0"},
			newestVerTag:    "1.8.0",
			newestVerDigest: dNew,
			want:            "1.8.0",
		},
		{
			name: "remembered version outranks the image label",
			c:    model.Container{Tag: "latest", Digest: dRun, ImageVersion: "9.9.9"},
			prior: model.UpdateStatus{
				Container: model.Container{Digest: dRun}, RunningVersion: "1.7.0",
			},
			hasPrior:        true,
			newestVerTag:    "1.9.0",
			newestVerDigest: dNew,
			want:            "1.7.0",
		},
		{
			name: "a version remembered from the base image's label is dropped",
			c:    model.Container{Tag: "latest", Digest: dRun, BaseVersion: "24.04"},
			prior: model.UpdateStatus{
				Container: model.Container{Digest: dRun}, RunningVersion: "24.04",
			},
			hasPrior:        true,
			newestVerTag:    "2026.03",
			newestVerDigest: dNew,
			want:            "",
		},
		{
			name:            "revision label is not shown as a version",
			c:               model.Container{Tag: "latest", Digest: dRun, ImageVersion: "6e5f64bd"},
			newestVerTag:    "2.0.0",
			newestVerDigest: dNew,
			want:            "",
		},
		{
			name:         "empty running digest never carries forward",
			c:            model.Container{Tag: "latest", Digest: ""},
			prior:        model.UpdateStatus{Container: model.Container{Digest: ""}, RunningVersion: "1.7.0"},
			hasPrior:     true,
			newestVerTag: "1.8.0",
			want:         "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decideRunningVersion(tc.c, tc.newestVerTag, tc.newestVerDigest, tc.prior, tc.hasPrior)
			if got != tc.want {
				t.Errorf("decideRunningVersion = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSweepRemembersLatestVersion(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "oh", Name: "openhands", Repo: "ghcr.io/x/openhands", Tag: "latest", Digest: "sha256:v18"},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/openhands": {tag: "latest", dig: "sha256:v18", verTag: "1.8.0", verDig: "sha256:v18"},
	}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := st.rows["oh"].RunningVersion; got != "1.8.0" {
		t.Fatalf("running version not remembered for up-to-date :latest: got %q, want 1.8.0", got)
	}
}

func TestSweepResolveErrorFallsBackToImageVersion(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "bv", Name: "bombvault", Repo: "ghcr.io/x/bombvault", Tag: "latest", Digest: "sha256:d", ImageVersion: "3.0.1"},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/bombvault": {err: errors.New("registry unreachable")},
	}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	row := st.rows["bv"]
	if row.Error == "" {
		t.Fatal("resolver error must be captured")
	}
	if row.RunningVersion != "3.0.1" {
		t.Fatalf("running version on resolve error = %q, want 3.0.1 (from image label)", row.RunningVersion)
	}
}

func TestSweepTransientFailureKeepsPriorVerdict(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "im", Name: "immich", Repo: "ghcr.io/x/immich", Tag: "latest", Digest: "sha256:d"},
	}}
	st := &fakeStore{}
	prior := model.UpdateStatus{
		Container:      model.Container{ID: "im", Name: "immich", Repo: "ghcr.io/x/immich", Tag: "latest", Digest: "sha256:d"},
		RunningVersion: "1.122.0",
		NewestTag:      "1.124.0",
		Kind:           model.KindMinor,
		Risk:           model.RiskMedium,
		RiskReason:     "2 minor versions",
		Changelog:      &model.Changelog{Provider: "github", Raw: "notes"},
	}
	_ = st.Upsert(prior)

	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/immich": {err: errors.New("tags/list: rate limited (429)")},
	}}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}

	row := st.rows["im"]
	if row.Error != "" {
		t.Errorf("transient failure surfaced an error %q; should stay silent with a prior row", row.Error)
	}
	if row.Kind != model.KindMinor || row.Risk != model.RiskMedium {
		t.Errorf("verdict not carried forward: kind=%s risk=%s", row.Kind, row.Risk)
	}
	if row.NewestTag != "1.124.0" || row.RunningVersion != "1.122.0" {
		t.Errorf("versions not carried forward: newest=%q running=%q", row.NewestTag, row.RunningVersion)
	}
	if row.Changelog == nil || row.Changelog.Raw != "notes" {
		t.Errorf("changelog not carried forward: %#v", row.Changelog)
	}
}

func TestSweepTransientFailureNoPriorSurfacesError(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "new", Name: "fresh", Repo: "ghcr.io/x/fresh", Tag: "latest", Digest: "sha256:d", ImageVersion: "2.0.0"},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/fresh": {err: errors.New("tags/list: rate limited (429)")},
	}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	row := st.rows["new"]
	if row.Error == "" {
		t.Error("first-sight transient failure must surface an error")
	}
	if row.Risk != model.RiskUnknown {
		t.Errorf("risk = %s, want unknown", row.Risk)
	}
	if row.RunningVersion != "2.0.0" {
		t.Errorf("running version = %q, want the image-label 2.0.0", row.RunningVersion)
	}
}

func TestSweepReturnsCollectorError(t *testing.T) {
	e := New(errCollector{}, fakeResolver{}, &fakeChangelog{}, &fakeStore{}, time.Hour)
	if err := e.Sweep(context.Background()); err == nil {
		t.Fatal("a collector failure must surface as a sweep error")
	}
}

func TestRunStopsOnContextCancel(t *testing.T) {
	e := New(fakeCollector{}, fakeResolver{}, &fakeChangelog{}, &fakeStore{}, time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.Run(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after context cancel")
	}
}

// countingResolver records how often each (repo, tag) is resolved.
type countingResolver struct {
	mu    sync.Mutex
	calls map[string]int
	res   resolveResult
}

func (c *countingResolver) Resolve(_ context.Context, repo, tag, _ string) (string, string, string, string, error) {
	c.mu.Lock()
	if c.calls == nil {
		c.calls = map[string]int{}
	}
	c.calls[repo+"|"+tag]++
	c.mu.Unlock()
	return c.res.tag, c.res.dig, c.res.verTag, c.res.verDig, c.res.err
}

func TestSweepSkipsContainersWithoutUpstream(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "l", Name: "local", Repo: "docker.io/library/myapp", Tag: "latest", IsLocal: true},
		{ID: "p", Name: "pinned", Repo: "ghcr.io/x/y", Tag: "", PinnedDigest: "sha256:aaa"},
		// A pin that also names a tag still runs the digest.
		{ID: "tp", Name: "tagged-pin", Repo: "ghcr.io/x/y", Tag: "1.2.3", PinnedDigest: "sha256:aaa"},
		{ID: "i", Name: "byid", Repo: "", Tag: ""},
	}}
	res := &countingResolver{}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)

	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep returned: %v", err)
	}
	if len(res.calls) != 0 {
		t.Errorf("resolver was called for upstream-less containers: %v", res.calls)
	}
	for id, wantReason := range map[string]string{
		"l":  "no registry digest (built or loaded locally), not checked against a registry",
		"p":  "pinned by digest, updates only when the pin changes",
		"tp": "pinned by digest, updates only when the pin changes",
		"i":  "referenced by image ID, no tag to compare",
	} {
		row := st.rows[id]
		if row.Kind != model.KindNone || row.Risk != model.RiskNone {
			t.Errorf("%s: kind/risk = %s/%s, want none/none", id, row.Kind, row.Risk)
		}
		if row.RiskReason != wantReason {
			t.Errorf("%s: reason = %q, want %q", id, row.RiskReason, wantReason)
		}
		if row.Error != "" {
			t.Errorf("%s: unexpected error %q", id, row.Error)
		}
	}
	for _, id := range []string{"l", "p", "tp", "i"} {
		if st.rows[id].Changelog == nil {
			t.Errorf("%s: expected a changelog resolved without an upstream, got none", id)
		}
	}
}

func TestSweepResolvesEachRepoTagOnce(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "a", Name: "db1", Repo: "docker.io/library/postgres", Tag: "16", Digest: "sha256:p"},
		{ID: "b", Name: "db2", Repo: "docker.io/library/postgres", Tag: "16", Digest: "sha256:p"},
		{ID: "c", Name: "db3-stopped", Repo: "docker.io/library/postgres", Tag: "16", Digest: "sha256:p", State: "exited"},
		{ID: "d", Name: "other", Repo: "docker.io/library/redis", Tag: "7", Digest: "sha256:r"},
	}}
	res := &countingResolver{res: resolveResult{tag: "16", dig: "sha256:p"}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)

	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep returned: %v", err)
	}
	if got := res.calls["docker.io/library/postgres|16"]; got != 1 {
		t.Errorf("postgres:16 resolved %d times, want exactly 1 for the whole sweep", got)
	}
	if got := res.calls["docker.io/library/redis|7"]; got != 1 {
		t.Errorf("redis:7 resolved %d times, want 1", got)
	}
	if len(st.rows) != 4 {
		t.Errorf("stored %d rows, want 4 (every container gets its own row)", len(st.rows))
	}
}

func TestCheckAcceptsMirrorDigestAsCurrent(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{
			ID: "m", Name: "mirrored", Repo: "docker.io/library/caddy", Tag: "2.7.0",
			Digest:  "sha256:mirror",
			Digests: []string{"sha256:mirror", "sha256:upstream"},
		},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"docker.io/library/caddy": {tag: "2.7.0", dig: "sha256:upstream"},
	}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)

	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep returned: %v", err)
	}
	row := st.rows["m"]
	if row.Kind != model.KindNone {
		t.Errorf("kind = %s, want none (mirror digest matches upstream, no phantom drift)", row.Kind)
	}
}

func TestSweepPrunesOrphanedRows(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "live", Name: "live", Repo: "docker.io/library/app", Tag: "1.0", Managed: true},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"docker.io/library/app": {tag: "1.0", dig: "sha256:a", verTag: "1.0", verDig: "sha256:a"},
	}}
	st := &fakeStore{rows: map[string]model.UpdateStatus{
		"live":   {Container: model.Container{ID: "live", Name: "live"}, Kind: model.KindNone},
		"orphan": {Container: model.Container{ID: "orphan", Name: "gone"}, Kind: model.KindNone},
	}}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if _, ok := st.rows["orphan"]; ok {
		t.Error("orphaned row (container no longer present) was not pruned")
	}
	if _, ok := st.rows["live"]; !ok {
		t.Error("live container row was wrongly pruned")
	}
}

// A template from a repository CA does not crawl gets a verdict only through
// its image, or as removed once GitHub says the repository moved.
func TestSweepUncrawledTemplateVerdicts(t *testing.T) {
	cases := []struct {
		name       string
		image      cafeed.Result
		imageFound bool
		repoStatus int
		wantUnm    string
		wantDep    bool
	}{
		{name: "listed under a moved template", image: cafeed.Result{Listed: true}, imageFound: true, repoStatus: 200},
		{name: "deprecated under its image", image: cafeed.Result{Listed: true, Deprecated: true, Note: "use X"}, imageFound: true, repoStatus: 200, wantDep: true},
		{name: "blacklisted image", image: cafeed.Result{Listed: false, Note: "gone from Docker Hub"}, imageFound: true, repoStatus: 200, wantUnm: "Removed from Community Applications: gone from Docker Hub"},
		{name: "unlisted from a renamed repo", repoStatus: 301, wantUnm: "Removed from Community Applications"},
		{name: "unlisted own repo in place", repoStatus: 200},
		{name: "unlisted private repo", repoStatus: 404},
		{name: "unlisted, GitHub unreachable", repoStatus: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			col := fakeCollector{list: []model.Container{
				{ID: "a", Name: "Storj", Repo: "docker.io/storjlabs/storagenode", Tag: "latest", Digest: "sha256:a", Managed: true},
			}}
			res := fakeResolver{byRepo: map[string]resolveResult{"docker.io/storjlabs/storagenode": {tag: "latest", dig: "sha256:a"}}}
			st := &fakeStore{}
			e := New(col, res, &fakeChangelog{}, st, time.Hour)
			e.templateURLs = func() map[string]string {
				return map[string]string{"storj": "https://raw.githubusercontent.com/old/templates/master/storagenode.xml"}
			}
			var probed []string
			e.checkURL = func(_ context.Context, url string) int { t.Errorf("unexpected template probe: %s", url); return 0 }
			e.repoStatus = func(_ context.Context, url string) int { probed = append(probed, url); return tc.repoStatus }
			e.caFeed = func(context.Context) (caFeedLookuper, error) {
				return fakeCAFeed{personal: true, image: tc.image, imageFound: tc.imageFound}, nil
			}
			if err := e.Sweep(context.Background()); err != nil {
				t.Fatalf("sweep: %v", err)
			}
			row := st.rows["a"]
			if row.UnmaintainedReason != tc.wantUnm || row.Unmaintained != (tc.wantUnm != "") {
				t.Errorf("unmaintained = %v %q, want %q", row.Unmaintained, row.UnmaintainedReason, tc.wantUnm)
			}
			if row.CADeprecated != tc.wantDep {
				t.Errorf("deprecated = %v, want %v", row.CADeprecated, tc.wantDep)
			}
			if tc.imageFound && len(probed) > 0 {
				t.Errorf("an app found by its image needs no repository probe, got %v", probed)
			}
			if !tc.imageFound && (len(probed) != 1 || probed[0] != "https://github.com/old/templates") {
				t.Errorf("want one probe of the template repository, got %v", probed)
			}
		})
	}
}

func TestSummaryInputCoversEveryReleaseOfTheSpan(t *testing.T) {
	entries := []model.ReleaseEntry{
		{Tag: "v1.3.0", Body: "newest only"},
		{Tag: "v1.2.0", Body: "drops the old config format\n"},
	}
	span := &model.Changelog{FromTag: "v1.1.0", ToTag: "v1.3.0", Raw: "newest only", Entries: entries}
	got := releaseNotes(span)
	for _, want := range []string{"## v1.3.0\nnewest only", "## v1.2.0\ndrops the old config format"} {
		if !strings.Contains(got, want) {
			t.Errorf("releaseNotes() = %q, missing %q", got, want)
		}
	}
	single := &model.Changelog{FromTag: "v1.9.0", ToTag: "v2.0.0", Raw: "just one", Entries: entries[:1]}
	if got := releaseNotes(single); got != "just one" {
		t.Errorf("single release: releaseNotes() = %q, want the raw text", got)
	}
}

func TestSummaryInputOfARollingTagIsTheNewestRelease(t *testing.T) {
	cl := &model.Changelog{FromTag: "latest", ToTag: "latest", Raw: "35.0.2", Entries: []model.ReleaseEntry{
		{Tag: "35.0.2-ls460", Body: "35.0.2"},
		{Tag: "previous-34.0.5-ls125", Body: "34.0.5"},
	}}
	if got := releaseNotes(cl); got != "35.0.2" {
		t.Errorf("releaseNotes() = %q, want only the newest release", got)
	}
}

func sweepMovedDigest(t *testing.T, entries []model.ReleaseEntry, applies func(model.UpdateStatus) bool) int {
	t.Helper()
	col := fakeCollector{list: []model.Container{
		{ID: "a", Name: "app", Repo: "ghcr.io/x/app", Tag: "latest", Digest: "sha256:old", ImageVersion: "1.9.0"},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/app": {tag: "latest", dig: "sha256:new"},
	}}
	st := &fakeStore{rows: map[string]model.UpdateStatus{
		"a": {Container: model.Container{ID: "a", Name: "app", Digest: "sha256:old"}, NewestDigest: "sha256:old", Kind: model.KindNone},
	}}
	nf := &fakeNotifier{}
	e := New(col, res, &fakeChangelog{entries: entries}, st, time.Hour).WithNotifier(nf).WithAutoApply(applies)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	return nf.count()
}

func TestSweepLeavesAnAutoAppliedUpdateToTheRunSummary(t *testing.T) {
	if n := sweepMovedDigest(t, nil, func(model.UpdateStatus) bool { return true }); n != 0 {
		t.Errorf("got %d notifications, want none", n)
	}
}

func TestSweepNotifiesAnUpdateAutoUpdateWillNotApply(t *testing.T) {
	if n := sweepMovedDigest(t, nil, func(model.UpdateStatus) bool { return false }); n != 1 {
		t.Errorf("got %d notifications, want 1", n)
	}
}

func TestSweepNotifiesWithoutAutoUpdate(t *testing.T) {
	if n := sweepMovedDigest(t, nil, nil); n != 1 {
		t.Errorf("got %d notifications, want 1", n)
	}
}

// Breaking notes ask for a step before the pull, so the run must not be the first
// the admin hears of them.
func TestSweepNotifiesACriticalUpdateAutoUpdateWouldApply(t *testing.T) {
	breaking := []model.ReleaseEntry{{Tag: "v2.0.0", Body: "## Breaking change\nConfig format changed."}}
	if n := sweepMovedDigest(t, breaking, func(model.UpdateStatus) bool { return true }); n != 1 {
		t.Errorf("got %d notifications, want 1", n)
	}
}

func TestSweepNotifiesABreakingReleaseOfAnUnknownRunningVersion(t *testing.T) {
	col := fakeCollector{list: []model.Container{
		{ID: "a", Name: "app", Repo: "ghcr.io/x/app", Tag: "latest", Digest: "sha256:old"},
	}}
	res := fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/app": {tag: "latest", dig: "sha256:new", verTag: "v2.0.0", verDig: "sha256:new"},
	}}
	cl := &fakeChangelog{entries: []model.ReleaseEntry{{Tag: "v2.0.0", Body: "Breaking change: the config format changed."}}}
	st := &fakeStore{rows: map[string]model.UpdateStatus{
		"a": {Container: model.Container{ID: "a", Name: "app", Digest: "sha256:old"}, NewestDigest: "sha256:old", Kind: model.KindNone},
	}}
	nf := &fakeNotifier{}
	e := New(col, res, cl, st, time.Hour).WithNotifier(nf).WithAutoApply(func(model.UpdateStatus) bool { return true })
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if row := st.rows["a"]; row.Risk != model.RiskCritical {
		t.Fatalf("want critical, got risk=%s reason=%q", row.Risk, row.RiskReason)
	}
	if nf.count() != 1 {
		t.Errorf("got %d notifications, want 1", nf.count())
	}
}

func queued(e *Engine) bool {
	select {
	case <-e.started:
		return true
	default:
		return false
	}
}

func TestARecreatedContainerIsCheckedAtOnce(t *testing.T) {
	st := &fakeStore{rows: map[string]model.UpdateStatus{"known": {Container: model.Container{ID: "known", Name: "nginx"}}}}
	e := New(fakeCollector{}, fakeResolver{}, &fakeChangelog{}, st, time.Hour)
	if e.Started(model.Container{ID: "known", Name: "nginx"}); queued(e) {
		t.Error("a restart of a container ShipLog knows was queued for a check")
	}
	// An update recreates the container under its name with a new id.
	if e.Started(model.Container{ID: "recreated", Name: "nginx"}); !queued(e) {
		t.Error("a recreated container was not queued for a check")
	}
}

func TestANewTemplateContainerIsCheckedAtOnce(t *testing.T) {
	e := New(fakeCollector{}, fakeResolver{}, &fakeChangelog{}, &fakeStore{rows: map[string]model.UpdateStatus{}}, time.Hour)
	if e.Started(model.Container{ID: "fresh", Name: "immich", Managed: true}); !queued(e) {
		t.Error("a container installed from a template was not queued for a check")
	}
}

func TestAPassingContainerWaitsForTheSweep(t *testing.T) {
	st := &fakeStore{rows: map[string]model.UpdateStatus{"known": {Container: model.Container{ID: "known", Name: "nginx"}}}}
	e := New(fakeCollector{}, fakeResolver{}, &fakeChangelog{}, st, time.Hour)
	// A build or a one-off docker run starts under a fresh id and a made-up name.
	if e.Started(model.Container{ID: "b1", Name: "fervent_robinson"}); queued(e) {
		t.Error("a one-off container was queued for a check")
	}
}

// closingNotifier records the updates it was told are applied.
type closingNotifier struct {
	fakeNotifier
	mu     sync.Mutex
	closed []string
}

func (c *closingNotifier) Resolve(_ context.Context, st model.UpdateStatus) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = append(c.closed, st.Container.Name+"@"+st.NewestDigest)
}

func TestAnAppliedUpdateClosesItsMessage(t *testing.T) {
	st := &fakeStore{rows: map[string]model.UpdateStatus{
		"a": {Container: model.Container{ID: "a", Name: "app", Repo: "ghcr.io/x/app", Tag: "1.0.0", Digest: "sha256:a1"},
			Kind: model.KindDigest, Risk: model.RiskLow, NewestTag: "1.0.0", NewestDigest: "sha256:a2"},
		"b": {Container: model.Container{ID: "b", Name: "other", Repo: "ghcr.io/x/other", Tag: "1.0.0", Digest: "sha256:b1"},
			Kind: model.KindDigest, Risk: model.RiskLow, NewestTag: "1.0.0", NewestDigest: "sha256:b2"},
	}}
	n := &closingNotifier{}
	e := New(fakeCollector{list: []model.Container{
		{ID: "a", Name: "app", Repo: "ghcr.io/x/app", Tag: "1.0.0", Digest: "sha256:a2"},
		{ID: "b", Name: "other", Repo: "ghcr.io/x/other", Tag: "1.0.0", Digest: "sha256:b1"},
	}}, fakeResolver{byRepo: map[string]resolveResult{
		"ghcr.io/x/app":   {tag: "1.0.0", dig: "sha256:a2"},
		"ghcr.io/x/other": {tag: "1.0.0", dig: "sha256:b2"},
	}}, &fakeChangelog{}, st, time.Hour).WithNotifier(n)
	if err := e.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(n.closed) != 1 || n.closed[0] != "app@sha256:a2" {
		t.Errorf("closed = %v, want the applied update of app alone", n.closed)
	}
}

// growingCollector lets a test add a container while Run is going.
type growingCollector struct {
	mu   sync.Mutex
	list []model.Container
}

func (g *growingCollector) List(context.Context) ([]model.Container, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]model.Container(nil), g.list...), nil
}

func (g *growingCollector) add(c model.Container) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.list = append(g.list, c)
}

// idOnlyCollector fails the test when the watch lists containers in full.
type idOnlyCollector struct {
	t    *testing.T
	list []model.Container
}

func (c idOnlyCollector) List(context.Context) ([]model.Container, error) {
	c.t.Error("the check for new containers inspected images instead of using ListIDs")
	return c.list, nil
}

func (c idOnlyCollector) ListIDs(context.Context) ([]model.Container, error) { return c.list, nil }

func TestUncheckedFindsANewContainerOnce(t *testing.T) {
	st := &fakeStore{rows: map[string]model.UpdateStatus{"a": {Container: model.Container{ID: "a"}}}}
	col := &growingCollector{list: []model.Container{{ID: "a"}}}
	e := New(col, fakeResolver{}, &fakeChangelog{}, st, time.Hour)

	if len(e.unchecked(context.Background())) > 0 {
		t.Fatal("every container has a row, yet a sweep was asked for")
	}
	col.add(model.Container{ID: "b", Managed: true})
	if len(e.unchecked(context.Background())) == 0 {
		t.Fatal("a new container did not ask for a sweep")
	}
	// The sweep could not store b; looking again must not start another one.
	if len(e.unchecked(context.Background())) > 0 {
		t.Fatal("the same unchecked container asked for a second sweep")
	}
	col.add(model.Container{ID: "c", Managed: true})
	if len(e.unchecked(context.Background())) == 0 {
		t.Fatal("a second new container did not ask for a sweep")
	}
}

func TestUncheckedReturnsOnlyTheContainersNotSeenBefore(t *testing.T) {
	st := &fakeStore{rows: map[string]model.UpdateStatus{"a": {Container: model.Container{ID: "a"}}}}
	col := &growingCollector{list: []model.Container{{ID: "a"}, {ID: "b", Managed: true}, {ID: "c", Managed: true}}}
	e := New(col, fakeResolver{}, &fakeChangelog{}, st, time.Hour)

	if got, want := e.unchecked(context.Background()), map[string]struct{}{"b": {}, "c": {}}; !maps.Equal(got, want) {
		t.Fatalf("unchecked() = %v, want %v", got, want)
	}
	col.add(model.Container{ID: "d", Managed: true})
	if got, want := e.unchecked(context.Background()), map[string]struct{}{"d": {}}; !maps.Equal(got, want) {
		t.Fatalf("unchecked() = %v, want %v", got, want)
	}
}

func TestUncheckedSkipsUnmanagedWhenTheyAreIgnored(t *testing.T) {
	// compose was recreated under a new ID, so ShipLog knows its name.
	col := fakeCollector{list: []model.Container{{ID: "compose-new", Name: "compose", Managed: false}}}
	known := func() *fakeStore {
		return &fakeStore{rows: map[string]model.UpdateStatus{"compose-old": {Container: model.Container{ID: "compose-old", Name: "compose"}}}}
	}
	e := New(col, fakeResolver{}, &fakeChangelog{}, known(), time.Hour).WithIgnoreUnmanaged(true)
	if len(e.unchecked(context.Background())) > 0 {
		t.Fatal("an ignored unmanaged container asked for a sweep")
	}
	e = New(col, fakeResolver{}, &fakeChangelog{}, known(), time.Hour)
	if len(e.unchecked(context.Background())) == 0 {
		t.Fatal("an unmanaged container that is not ignored did not ask for a sweep")
	}
}

func TestUncheckedListsOnlyIDsWhenTheCollectorCan(t *testing.T) {
	col := idOnlyCollector{t: t, list: []model.Container{{ID: "new", Managed: true}}}
	e := New(col, fakeResolver{}, &fakeChangelog{}, &fakeStore{}, time.Hour)
	if len(e.unchecked(context.Background())) == 0 {
		t.Fatal("a new container did not ask for a sweep")
	}
}

func TestUncheckedStaysQuietWhenDockerCannotBeRead(t *testing.T) {
	e := New(errCollector{}, fakeResolver{}, &fakeChangelog{}, &fakeStore{}, time.Hour)
	if len(e.unchecked(context.Background())) > 0 {
		t.Fatal("a failed container list asked for a sweep")
	}
}

func TestRunChecksANewContainerBeforeTheInterval(t *testing.T) {
	col := &growingCollector{list: []model.Container{{ID: "a", Name: "a", Repo: "r", Tag: "latest", Digest: "sha256:1"}}}
	res := fakeResolver{byRepo: map[string]resolveResult{"r": {tag: "latest", dig: "sha256:1"}}}
	st := &fakeStore{}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)
	e.watch = 10 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go e.Run(ctx)

	waitForRow := func(id string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := st.Get(id); err == nil {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("container %s got no status before the interval", id)
	}
	waitForRow("a")
	col.add(model.Container{ID: "b", Name: "b", Repo: "r", Tag: "latest", Digest: "sha256:1", Managed: true})
	waitForRow("b")
}

func TestRunChecksOnlyTheNewContainer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		col := &growingCollector{list: []model.Container{{ID: "a", Name: "a", Repo: "ra", Tag: "latest", Digest: "sha256:1"}}}
		res := &countingResolver{res: resolveResult{tag: "latest", dig: "sha256:1"}}
		st := &fakeStore{}
		e := New(col, res, &fakeChangelog{}, st, time.Hour)
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			e.Run(ctx)
			close(done)
		}()
		synctest.Wait()
		before, err := st.Get("a")
		if err != nil {
			t.Fatalf("the first sweep stored no row for a: %v", err)
		}

		col.add(model.Container{ID: "b", Name: "b", Repo: "rb", Tag: "latest", Digest: "sha256:1", Managed: true})
		time.Sleep(e.watch + time.Second)
		synctest.Wait()
		cancel()
		<-done

		if _, err := st.Get("b"); err != nil {
			t.Fatalf("the new container got no row: %v", err)
		}
		if after, _ := st.Get("a"); !after.CheckedAt.Equal(before.CheckedAt) {
			t.Errorf("a was checked again at %v after its first check at %v", after.CheckedAt, before.CheckedAt)
		}
		res.mu.Lock()
		defer res.mu.Unlock()
		if want := map[string]int{"ra|latest": 1, "rb|latest": 1}; !maps.Equal(res.calls, want) {
			t.Errorf("resolver calls = %v, want %v", res.calls, want)
		}
	})
}

func TestSweepOfNewContainersLeavesTheOtherRowsAlone(t *testing.T) {
	kept := model.UpdateStatus{Container: model.Container{ID: "x", Name: "x"}, RiskReason: "from the last full sweep"}
	st := &fakeStore{rows: map[string]model.UpdateStatus{
		"x":        kept,
		"plex-old": {Container: model.Container{ID: "plex-old", Name: "plex"}},
	}}
	col := fakeCollector{list: []model.Container{
		{ID: "x", Name: "x", Repo: "rx", Tag: "latest", Digest: "sha256:1"},
		{ID: "plex-new", Name: "plex", Repo: "rp", Tag: "latest", Digest: "sha256:1"},
	}}
	res := &countingResolver{res: resolveResult{tag: "latest", dig: "sha256:1"}}
	e := New(col, res, &fakeChangelog{}, st, time.Hour)

	if err := e.sweep(context.Background(), map[string]struct{}{"plex-new": {}}); err != nil {
		t.Fatalf("sweep() error = %v", err)
	}
	if got, _ := st.Get("x"); got.RiskReason != kept.RiskReason || !got.CheckedAt.Equal(kept.CheckedAt) {
		t.Errorf("row x = %+v, want it untouched", got)
	}
	if _, err := st.Get("plex-new"); err != nil {
		t.Errorf("the new container got no row: %v", err)
	}
	// Unraid recreated plex under a new ID, and its old row would show plex twice.
	if _, err := st.Get("plex-old"); err == nil {
		t.Error("the row of the replaced container is still there")
	}
	if want := map[string]int{"rp|latest": 1}; !maps.Equal(res.calls, want) {
		t.Errorf("resolver calls = %v, want %v", res.calls, want)
	}
}

// lossyStore loses every row written for the container lose.
type lossyStore struct {
	*fakeStore
	lose string
}

func (l lossyStore) Upsert(s model.UpdateStatus) error {
	if s.Container.ID == l.lose {
		return errors.New("disk full")
	}
	return l.fakeStore.Upsert(s)
}

// runEngine starts e.Run inside the synctest bubble and returns a func that
// stops it and waits for it to return.
func runEngine(t *testing.T, e *Engine) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		e.Run(ctx)
		close(done)
	}()
	synctest.Wait()
	return func() {
		cancel()
		<-done
	}
}

func (c *countingResolver) count(repo string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls[repo+"|latest"]
}

func TestRunLeavesOneOffContainersForTheSweep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		col := &growingCollector{list: []model.Container{{ID: "a", Name: "nginx", Repo: "ra", Tag: "latest", Digest: "sha256:1", Managed: true}}}
		res := &countingResolver{res: resolveResult{tag: "latest", dig: "sha256:1"}}
		st := &fakeStore{}
		e := New(col, res, &fakeChangelog{}, st, time.Hour)
		stop := runEngine(t, e)

		// A build or a one-off docker run starts under a fresh ID and a made-up name.
		oneOff := model.Container{ID: "b1", Name: "fervent_robinson", Repo: "rb", Tag: "latest", Digest: "sha256:1"}
		col.add(oneOff)
		e.Started(oneOff)
		time.Sleep(2*e.watch + time.Second)
		synctest.Wait()
		stop()

		if _, err := st.Get("b1"); err == nil {
			t.Error("the one-off container was checked before the sweep")
		}
		if got := res.count("ra") + res.count("rb"); got != 1 {
			t.Errorf("resolver calls = %v, want the first sweep alone", res.calls)
		}
	})
}

func TestRunChecksANewContainerOnce(t *testing.T) {
	tests := []struct {
		name      string
		c         model.Container
		lookFirst bool // the minute look runs before the event
		event     bool // Started hears of it
		lost      bool // its row cannot be stored
	}{
		{name: "template install heard as an event", c: model.Container{ID: "n", Name: "immich", Managed: true}, event: true},
		{name: "recreated container heard as an event", c: model.Container{ID: "n", Name: "nginx"}, event: true},
		{name: "missed event caught by the look", c: model.Container{ID: "n", Name: "immich", Managed: true}},
		{name: "event then look with the row lost", c: model.Container{ID: "n", Name: "immich", Managed: true}, event: true, lost: true},
		{name: "look then event with the row lost", c: model.Container{ID: "n", Name: "immich", Managed: true}, lookFirst: true, event: true, lost: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				col := &growingCollector{list: []model.Container{{ID: "a", Name: "nginx", Repo: "ra", Tag: "latest", Digest: "sha256:1", Managed: true}}}
				res := &countingResolver{res: resolveResult{tag: "latest", dig: "sha256:1"}}
				var st Storer = &fakeStore{}
				if tt.lost {
					st = lossyStore{fakeStore: &fakeStore{}, lose: tt.c.ID}
				}
				e := New(col, res, &fakeChangelog{}, st, time.Hour)
				stop := runEngine(t, e)
				defer stop()

				c := tt.c
				c.Repo, c.Tag, c.Digest = "rn", "latest", "sha256:1"
				col.add(c)
				if tt.lookFirst {
					time.Sleep(e.watch + time.Second)
					synctest.Wait()
				}
				if tt.event {
					e.Started(c)
					synctest.Wait()
					if got := res.count("rn"); got != 1 {
						t.Errorf("after the event %s was checked %d times, want 1", c.Name, got)
					}
				}
				time.Sleep(2*e.watch + time.Second)
				synctest.Wait()

				if got := res.count("rn"); got != 1 {
					t.Errorf("%s was checked %d times, want 1", c.Name, got)
				}
				if got := res.count("ra"); got != 1 {
					t.Errorf("nginx was checked %d times, want only by the first sweep", got)
				}
			})
		})
	}
}

func TestPriorSummaryIsReusedOnlyForTheSameNotes(t *testing.T) {
	sum := &model.AISummary{Bullets: []string{"Adds a dark mode."}, Model: "z-ai/glm-4.6"}
	prior := model.UpdateStatus{Changelog: &model.Changelog{FromTag: "1.0.0", ToTag: "1.1.0", Raw: "notes", Summary: sum}}
	same := &model.Changelog{FromTag: "1.0.0", ToTag: "1.1.0", Raw: "notes"}
	if got := priorSummary(prior, true, same, nil); got != sum {
		t.Error("unchanged notes keep the summary of the last check")
	}
	for name, cl := range map[string]*model.Changelog{
		"newer target": {FromTag: "1.0.0", ToTag: "1.2.0", Raw: "notes"},
		"new running":  {FromTag: "1.0.1", ToTag: "1.1.0", Raw: "notes"},
		"edited notes": {FromTag: "1.0.0", ToTag: "1.1.0", Raw: "notes, edited"},
	} {
		if priorSummary(prior, true, cl, nil) != nil {
			t.Errorf("%s: a changed span needs a new summary", name)
		}
	}
	if priorSummary(prior, false, same, nil) != nil {
		t.Error("without a prior row there is nothing to reuse")
	}
	if priorSummary(model.UpdateStatus{Changelog: &model.Changelog{FromTag: "1.0.0", ToTag: "1.1.0", Raw: "notes"}}, true, same, nil) != nil {
		t.Error("a prior check without a summary has none to give")
	}
}

// writer is a Summarizer that writes with one model.
type writer struct{ model string }

func (w writer) Summarize(context.Context, model.Container, string, string, string) (*model.AISummary, bool) {
	return nil, false
}
func (w writer) Writes(id string) bool { return id == w.model }

func TestPriorSummaryIsDroppedAfterAModelChange(t *testing.T) {
	sum := &model.AISummary{Bullets: []string{"Adds a dark mode."}, Model: "z-ai/glm-4.6"}
	prior := model.UpdateStatus{Changelog: &model.Changelog{FromTag: "1.0.0", ToTag: "1.1.0", Raw: "notes", Summary: sum}}
	same := &model.Changelog{FromTag: "1.0.0", ToTag: "1.1.0", Raw: "notes"}
	if priorSummary(prior, true, same, writer{"z-ai/glm-4.6"}) != sum {
		t.Error("the same model keeps its summary")
	}
	if priorSummary(prior, true, same, writer{"llama3"}) != nil {
		t.Error("a summary from a model no longer set needs asking again")
	}
}

func TestAFinishedSweepHandsOnTheContainersItCovers(t *testing.T) {
	col, res, st := threeMoved()
	col.list[1].Managed = true
	var got [][]string
	look := func(_ context.Context, names []string) { got = append(got, names) }
	e := New(col, res, &fakeChangelog{}, st, time.Hour).WithTemplateWatch(look)
	_ = e.Sweep(context.Background())
	_ = e.WithIgnoreUnmanaged(true).Sweep(context.Background())
	if want := [][]string{{"app-a", "app-b", "app-c"}, {"app-b"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("handed on %v, want %v", got, want)
	}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	got = nil
	if _ = e.Sweep(stopped); got != nil {
		t.Errorf("a cancelled sweep handed on %v", got)
	}
}
