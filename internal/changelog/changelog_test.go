package changelog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/shiplog/internal/model"
)

// releasesJSON lists six releases newest first, one more than the recent cap.
const releasesJSON = `[
{"tag_name":"v2.0.0","body":"sixth feature","html_url":"https://github.com/o/r/releases/tag/v2.0.0","published_at":"2026-06-01T00:00:00Z"},
{"tag_name":"v1.5.0","body":"fifth feature","html_url":"https://github.com/o/r/releases/tag/v1.5.0","published_at":"2026-05-01T00:00:00Z"},
{"tag_name":"v1.4.0","body":"fourth feature","html_url":"https://github.com/o/r/releases/tag/v1.4.0","published_at":"2026-04-01T00:00:00Z"},
{"tag_name":"v1.3.0","body":"third feature","html_url":"https://github.com/o/r/releases/tag/v1.3.0","published_at":"2026-03-01T00:00:00Z"},
{"tag_name":"v1.2.0","body":"second feature","html_url":"https://github.com/o/r/releases/tag/v1.2.0","published_at":"2026-02-01T00:00:00Z"},
{"tag_name":"v1.1.0","body":"first feature","html_url":"https://github.com/o/r/releases/tag/v1.1.0","published_at":"2026-01-01T00:00:00Z"}
]`

func fakeGitHub(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/o/r/releases":
			_, _ = w.Write([]byte(releasesJSON))
		case "/repos/o/r":
			_, _ = w.Write([]byte(`{"archived":false}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestGitHub_Get_ExactVersionMatch(t *testing.T) {
	srv := fakeGitHub(t)
	gh := New("")
	gh.baseURL = srv.URL

	c := model.Container{Source: "https://github.com/o/r"}
	cl, ok := gh.Get(context.Background(), c, "v1.1.0", "v1.2.0")
	if !ok || cl == nil {
		t.Fatalf("expected a handled changelog, got (%v, %v)", cl, ok)
	}
	if cl.Provider != "github" {
		t.Errorf("Provider = %q, want github", cl.Provider)
	}
	if len(cl.Entries) != 1 || cl.Entries[0].Tag != "v1.2.0" {
		t.Fatalf("expected 1 entry v1.2.0 (the exact match), got %#v", cl.Entries)
	}
	if cl.Recent {
		t.Error("Recent = true, want false for an exact version match")
	}
	if cl.Entries[0].Body != "second feature" || cl.Raw != "second feature" {
		t.Errorf("body/raw not mapped to the matched release: body=%q raw=%q", cl.Entries[0].Body, cl.Raw)
	}
	if cl.Entries[0].URL != "https://github.com/o/r/releases/tag/v1.2.0" {
		t.Errorf("html_url not mapped: %q", cl.Entries[0].URL)
	}
	if cl.Entries[0].PublishedAt.IsZero() {
		t.Error("PublishedAt not parsed")
	}
	if cl.URL != "https://github.com/o/r/releases" {
		t.Errorf("URL = %q, want repo releases link", cl.URL)
	}
	if cl.FromTag != "v1.1.0" || cl.ToTag != "v1.2.0" {
		t.Errorf("From/To = %q/%q", cl.FromTag, cl.ToTag)
	}
}

func TestGitHub_Get_ExactVersionMatch_VPrefixTolerant(t *testing.T) {
	srv := fakeGitHub(t)
	gh := New("")
	gh.baseURL = srv.URL

	c := model.Container{Source: "https://github.com/o/r"}
	cl, ok := gh.Get(context.Background(), c, "1.1.0", "1.2.0")
	if !ok || cl == nil {
		t.Fatalf("expected a handled changelog, got (%v, %v)", cl, ok)
	}
	if len(cl.Entries) != 1 || cl.Entries[0].Tag != "v1.2.0" || cl.Recent {
		t.Fatalf("expected exact match v1.2.0 with Recent=false, got %#v Recent=%v", cl.Entries, cl.Recent)
	}
}

func TestGitHub_Get_RollingTag_ShowsRecent(t *testing.T) {
	srv := fakeGitHub(t)
	gh := New("")
	gh.baseURL = srv.URL
	c := model.Container{Source: "https://github.com/o/r"}

	cl, ok := gh.Get(context.Background(), c, "latest", "latest")
	if !ok || cl == nil {
		t.Fatal("expected a handled changelog")
	}
	if !cl.Recent {
		t.Error("Recent = false, want true for a rolling tag")
	}
	if len(cl.Entries) != 5 {
		t.Fatalf("expected 5 recent entries (cap of 6 available), got %d: %#v", len(cl.Entries), cl.Entries)
	}
	if cl.Entries[0].Tag != "v2.0.0" {
		t.Errorf("newest-first ordering broken: entries[0] = %q, want v2.0.0", cl.Entries[0].Tag)
	}
	if cl.Raw != "sixth feature" {
		t.Errorf("Raw = %q, want the newest release body", cl.Raw)
	}
}

func TestGitHub_Get_NoMatchingRelease_ShowsRecent(t *testing.T) {
	srv := fakeGitHub(t)
	gh := New("")
	gh.baseURL = srv.URL
	c := model.Container{Source: "https://github.com/o/r"}

	cl, ok := gh.Get(context.Background(), c, "v1.1.0", "v9.9.9")
	if !ok || cl == nil {
		t.Fatalf("expected a handled changelog, got (%v, %v)", cl, ok)
	}
	if !cl.Recent {
		t.Error("Recent = false, want true when no release matches toTag")
	}
	if len(cl.Entries) != 5 || cl.Entries[0].Tag != "v2.0.0" {
		t.Fatalf("expected recent N starting at v2.0.0, got %#v", cl.Entries)
	}
}

func TestGitHub_Get_VersionSpan_ListsIntermediate(t *testing.T) {
	srv := fakeGitHub(t)
	gh := New("")
	gh.baseURL = srv.URL
	c := model.Container{Source: "https://github.com/o/r"}

	cl, ok := gh.Get(context.Background(), c, "v1.1.0", "v1.4.0")
	if !ok || cl == nil {
		t.Fatal("expected a handled changelog")
	}
	if len(cl.Entries) != 3 {
		t.Fatalf("expected 3 span entries, got %d: %#v", len(cl.Entries), cl.Entries)
	}
	if cl.Entries[0].Tag != "v1.4.0" || cl.Entries[2].Tag != "v1.2.0" {
		t.Errorf("span order wrong (want newest-first v1.4.0..v1.2.0): %#v", cl.Entries)
	}
	if !cl.Recent {
		t.Error("Recent = false, want true for a multi-release span")
	}
	if cl.Raw != "fourth feature" {
		t.Errorf("Raw = %q, want the newest span release body", cl.Raw)
	}
}

func TestGitHub_Get_CachesList_And304Revalidates(t *testing.T) {
	const etag = `"v1-list-etag"`
	var releasesCalls, archivedCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/o/r/releases":
			releasesCalls++
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", etag)
			_, _ = w.Write([]byte(releasesJSON))
		case "/repos/o/r":
			archivedCalls++
			_, _ = w.Write([]byte(`{"archived":false}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	gh := New("")
	gh.baseURL = srv.URL
	c := model.Container{Source: "https://github.com/o/r"}

	if _, ok := gh.Get(context.Background(), c, "latest", "latest"); !ok {
		t.Fatal("first Get: expected handled")
	}
	if releasesCalls != 1 || archivedCalls != 1 {
		t.Fatalf("after first Get: releasesCalls=%d archivedCalls=%d, want 1/1", releasesCalls, archivedCalls)
	}

	if _, ok := gh.Get(context.Background(), c, "latest", "latest"); !ok {
		t.Fatal("second Get: expected handled")
	}
	if releasesCalls != 1 || archivedCalls != 1 {
		t.Fatalf("within TTL a second Get must not touch the API: releasesCalls=%d archivedCalls=%d, want 1/1", releasesCalls, archivedCalls)
	}

	// A stale cache is revalidated, and the 304 keeps it without refetching
	// the archived flag.
	gh.ttl = 0
	cl, ok := gh.Get(context.Background(), c, "latest", "latest")
	if !ok || cl == nil {
		t.Fatal("third Get: expected handled")
	}
	if releasesCalls != 2 {
		t.Errorf("after TTL expiry the list must be revalidated: releasesCalls=%d, want 2", releasesCalls)
	}
	if archivedCalls != 1 {
		t.Errorf("a 304 must not rebuild the cache (no new archived call): archivedCalls=%d, want 1", archivedCalls)
	}
	if len(cl.Entries) != 5 || cl.Entries[0].Tag != "v2.0.0" {
		t.Errorf("304 must keep the cached data, got %#v", cl.Entries)
	}
}

func TestGitHub_Get_DeprecatedWhenArchived(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/o/r/releases":
			_, _ = w.Write([]byte(releasesJSON))
		case "/repos/o/r":
			_, _ = w.Write([]byte(`{"archived":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	gh := New("")
	gh.baseURL = srv.URL
	c := model.Container{Source: "https://github.com/o/r"}
	cl, ok := gh.Get(context.Background(), c, "latest", "latest")
	if !ok || cl == nil {
		t.Fatal("expected a handled changelog")
	}
	if !cl.Deprecated {
		t.Error("expected Deprecated=true for an archived repo")
	}
}

func TestGitHub_Get_NonGitHubSource_NotHandled(t *testing.T) {
	gh := New("")
	c := model.Container{Source: "https://gitlab.com/o/r"}
	cl, ok := gh.Get(context.Background(), c, "v1.0.0", "v2.0.0")
	if ok || cl != nil {
		t.Fatalf("non-github source: got (%v, %v), want (nil, false)", cl, ok)
	}
}

func TestGitHub_Get_EmptySource_NotHandled(t *testing.T) {
	gh := New("")
	c := model.Container{Source: ""}
	cl, ok := gh.Get(context.Background(), c, "v1.0.0", "v2.0.0")
	if ok || cl != nil {
		t.Fatalf("empty source: got (%v, %v), want (nil, false)", cl, ok)
	}
}

func TestGitHub_Get_APIError_FallsThrough(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	gh := New("")
	gh.baseURL = srv.URL
	c := model.Container{Source: "https://github.com/o/r"}
	cl, ok := gh.Get(context.Background(), c, "v1.0.0", "v2.0.0")
	if ok || cl != nil {
		t.Fatalf("api error: got (%v, %v), want (nil, false)", cl, ok)
	}
}

// An empty releases list falls through, so it does not shadow the Fallback.
func TestGitHub_Get_EmptyReleases_FallsThrough(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/o/r/releases":
			_, _ = w.Write([]byte(`[]`))
		case "/repos/o/r":
			_, _ = w.Write([]byte(`{"archived":false}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	gh := New("")
	gh.baseURL = srv.URL
	c := model.Container{Source: "https://github.com/o/r"}
	cl, ok := gh.Get(context.Background(), c, "v9.0.0", "v9.9.9")
	if ok || cl != nil {
		t.Fatalf("empty releases: got (%v, %v), want (nil, false)", cl, ok)
	}
}

func TestGitHub_Get_RateLimited_NoCache_Handled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
	}))
	t.Cleanup(srv.Close)
	gh := New("")
	gh.baseURL = srv.URL
	c := model.Container{Source: "https://github.com/o/r"}
	cl, ok := gh.Get(context.Background(), c, "latest", "latest")
	if !ok || cl == nil {
		t.Fatalf("rate-limited with no cache: got (%v, %v), want a handled changelog", cl, ok)
	}
	if !cl.RateLimited {
		t.Error("RateLimited = false, want true")
	}
	if cl.Provider != "github" {
		t.Errorf("Provider = %q, want github", cl.Provider)
	}
	if cl.URL != "https://github.com/o/r/releases" {
		t.Errorf("URL = %q, want repo releases link", cl.URL)
	}
	if len(cl.Entries) != 0 {
		t.Errorf("expected no entries in a rate-limit note, got %#v", cl.Entries)
	}
}

func TestGitHub_Get_RejectedTokenFallsBackToAnonymous(t *testing.T) {
	var auth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		if r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/releases") {
			_, _ = w.Write([]byte(releasesJSON))
			return
		}
		_, _ = w.Write([]byte(`{"archived":true}`))
	}))
	defer srv.Close()
	gh := New("expired")
	gh.baseURL = srv.URL

	for _, repo := range []string{"o/r", "o/other"} {
		cl, ok := gh.Get(context.Background(), model.Container{Source: "https://github.com/" + repo}, "v1.1.0", "v1.2.0")
		if !ok || cl == nil || len(cl.Entries) != 1 || !cl.Deprecated {
			t.Fatalf("%s: got (%+v, %v), want the public release list and the archived flag", repo, cl, ok)
		}
	}
	// GitHub locks a client out after repeated bad credentials.
	if want := []string{"Bearer expired", "", "", "", ""}; !slices.Equal(auth, want) {
		t.Errorf("Authorization headers = %q, want the rejected token sent once", auth)
	}
}

func TestGitHub_Get_RejectedTokenIsTriedAgainLater(t *testing.T) {
	var auth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	gh := New("tok")
	gh.baseURL = srv.URL
	gh.rejectedAt = time.Now().Add(-2 * tokenRetry)

	gh.Get(context.Background(), model.Container{Source: "https://github.com/o/r"}, "", "latest")
	if len(auth) == 0 || auth[0] != "Bearer tok" {
		t.Errorf("Authorization headers = %q, want the token tried again", auth)
	}
}

func TestIsRateLimited(t *testing.T) {
	mk := func(code int, remaining string) *http.Response {
		h := http.Header{}
		if remaining != "" {
			h.Set("X-RateLimit-Remaining", remaining)
		}
		return &http.Response{StatusCode: code, Header: h}
	}
	cases := []struct {
		name string
		resp *http.Response
		want bool
	}{
		{"403 with remaining 0 is rate limited", mk(http.StatusForbidden, "0"), true},
		{"429 with remaining 0 is rate limited", mk(http.StatusTooManyRequests, "0"), true},
		{"403 with remaining left is not rate limited", mk(http.StatusForbidden, "12"), false},
		{"403 without the header is not rate limited", mk(http.StatusForbidden, ""), false},
		{"404 is never rate limited", mk(http.StatusNotFound, "0"), false},
	}
	for _, c := range cases {
		if got := isRateLimited(c.resp); got != c.want {
			t.Errorf("%s: isRateLimited = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestGitHub_Get_TrailingGitAndSlash(t *testing.T) {
	srv := fakeGitHub(t)
	gh := New("")
	gh.baseURL = srv.URL
	for _, src := range []string{
		"https://github.com/o/r.git",
		"https://github.com/o/r/",
	} {
		c := model.Container{Source: src}
		cl, ok := gh.Get(context.Background(), c, "latest", "latest")
		if !ok || cl == nil {
			t.Fatalf("source %q: expected handled changelog", src)
		}
		if len(cl.Entries) == 0 || cl.Entries[0].Tag != "v2.0.0" {
			t.Errorf("source %q: entries = %#v, want newest-first starting at v2.0.0", src, cl.Entries)
		}
	}
}

func TestFallback_AlwaysHandled(t *testing.T) {
	fb := Fallback{}
	c := model.Container{Source: "https://github.com/o/r"}
	cl, ok := fb.Get(context.Background(), c, "v1.0.0", "v2.0.0")
	if !ok || cl == nil {
		t.Fatalf("fallback must always handle, got (%v, %v)", cl, ok)
	}
	if cl.Provider != "fallback" {
		t.Errorf("Provider = %q, want fallback", cl.Provider)
	}
	if cl.Raw != "" {
		t.Errorf("Raw = %q, want empty", cl.Raw)
	}
	if len(cl.Entries) != 0 {
		t.Errorf("len(Entries) = %d, want 0", len(cl.Entries))
	}
	if cl.URL != "https://github.com/o/r/releases" {
		t.Errorf("URL = %q, want github releases link", cl.URL)
	}
	if cl.FromTag != "v1.0.0" || cl.ToTag != "v2.0.0" {
		t.Errorf("From/To = %q/%q", cl.FromTag, cl.ToTag)
	}
}

func TestFallback_NonURLSource_EmptyURL(t *testing.T) {
	fb := Fallback{}
	c := model.Container{Source: ""}
	cl, ok := fb.Get(context.Background(), c, "v1.0.0", "v2.0.0")
	if !ok || cl == nil {
		t.Fatal("fallback must always handle")
	}
	if cl.URL != "" {
		t.Errorf("URL = %q, want empty for non-URL source", cl.URL)
	}
}

func TestChain_FallsThroughToFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	gh := New("")
	gh.baseURL = srv.URL

	ch := Chain{gh, Fallback{}}
	c := model.Container{Source: ""}
	cl, ok := ch.Get(context.Background(), c, "v1.0.0", "v2.0.0")
	if !ok || cl == nil {
		t.Fatalf("chain must be handled by fallback, got (%v, %v)", cl, ok)
	}
	if cl.Provider != "fallback" {
		t.Errorf("Provider = %q, want fallback", cl.Provider)
	}
}

func TestChain_PicksGitHubFirst(t *testing.T) {
	srv := fakeGitHub(t)
	gh := New("")
	gh.baseURL = srv.URL

	ch := Chain{gh, Fallback{}}
	c := model.Container{Source: "https://github.com/o/r"}
	cl, ok := ch.Get(context.Background(), c, "v1.1.0", "v1.3.0")
	if !ok || cl == nil {
		t.Fatalf("chain must be handled, got (%v, %v)", cl, ok)
	}
	if cl.Provider != "github" {
		t.Errorf("Provider = %q, want github (first handler wins)", cl.Provider)
	}
}

func TestChain_NoneHandled(t *testing.T) {
	gh := New("")
	ch := Chain{gh}
	c := model.Container{Source: ""}
	cl, ok := ch.Get(context.Background(), c, "v1.0.0", "v2.0.0")
	if ok || cl != nil {
		t.Fatalf("no handler: got (%v, %v), want (nil, false)", cl, ok)
	}
}
