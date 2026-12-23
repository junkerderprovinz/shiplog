package tokens

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	kit "github.com/junkerderprovinz/parleyport/kit/notify"
)

var now = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

type memory map[string]string

func (m memory) GetMeta(k string) (string, error) { return m[k], nil }
func (m memory) SetMeta(k, v string) error        { m[k] = v; return nil }

// desk is one GitHub token, what GitHub says about it and the messages sent.
type desk struct {
	secret string
	until  time.Time
	err    error
	asked  int
	sent   []string
	at     time.Time
}

func (d *desk) watch(store memory) *Watch {
	return &Watch{
		Tokens: []Token{{
			ID: "github", Name: "GitHub token", Page: "https://example.org/guide",
			Secret: func() string { return d.secret },
			Ask: func(context.Context, string) (time.Time, error) {
				d.asked++
				return d.until, d.err
			},
		}},
		Store: store,
		Send: func(_ context.Context, e kit.Event) error {
			d.sent = append(d.sent, e.Title)
			return nil
		},
		now: func() time.Time { return d.at },
	}
}

func TestLookReportsWhatTheProviderSays(t *testing.T) {
	soon := now.Add(72 * time.Hour)
	for name, tc := range map[string]struct {
		d    desk
		want []State
	}{
		"no token":  {desk{}, []State{}},
		"valid":     {desk{secret: "a"}, []State{{ID: "github", State: "valid"}}},
		"expires":   {desk{secret: "a", until: soon}, []State{{ID: "github", State: "valid", Expires: &soon}}},
		"rejected":  {desk{secret: "a", err: ErrRejected}, []State{{ID: "github", State: "rejected"}}},
		"no answer": {desk{secret: "a", err: errors.New("timeout")}, []State{{ID: "github", State: "unknown"}}},
	} {
		tc.d.at = now
		if got := tc.d.watch(memory{}).Look(context.Background()); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, tc.want)
		}
	}
}

func TestCheckJudgesATypedTokenWithoutAnnouncingIt(t *testing.T) {
	d := &desk{secret: "saved", at: now, err: ErrRejected}
	w := d.watch(memory{})
	if got, ok := w.Check(context.Background(), "github", "typed"); !ok || got != (State{ID: "github", State: "rejected"}) {
		t.Errorf("got %+v, %v", got, ok)
	}
	if len(d.sent) != 0 {
		t.Errorf("sent %q", d.sent)
	}
	if _, ok := w.Check(context.Background(), "gitlab", "typed"); ok || d.asked != 1 {
		t.Errorf("an unknown token was checked, %d asked", d.asked)
	}
}

func TestLookAsksOnceADayAndAtOnceForANewToken(t *testing.T) {
	d := &desk{secret: "a", at: now}
	w := d.watch(memory{})
	look := func(wantAsked int, when string) {
		t.Helper()
		w.Look(context.Background())
		if d.asked != wantAsked {
			t.Errorf("%s: asked %d times, want %d", when, d.asked, wantAsked)
		}
	}
	look(1, "first look")
	d.at = now.Add(23 * time.Hour)
	look(1, "same day")
	d.secret = "b"
	look(2, "new token")
	d.at = d.at.Add(25 * time.Hour)
	look(3, "next day")

	d.err = errors.New("timeout")
	d.at = d.at.Add(25 * time.Hour)
	look(4, "no answer")
	d.at = d.at.Add(time.Hour)
	look(5, "an hour after no answer")
}

func TestEachNoticeGoesOutOnce(t *testing.T) {
	store := memory{}
	d := &desk{secret: "a", at: now, until: now.Add(20 * 24 * time.Hour)}
	// A restart forgets what was asked but not what was announced.
	look := func() { d.watch(store).Look(context.Background()) }

	look()
	if len(d.sent) != 0 {
		t.Fatalf("20 days ahead: sent %q", d.sent)
	}
	d.at = now.Add(14 * 24 * time.Hour)
	look()
	look()
	if want := []string{"GitHub token expires on 12 January 2027"}; !reflect.DeepEqual(d.sent, want) {
		t.Fatalf("6 days ahead: sent %q, want %q", d.sent, want)
	}
	d.err = errors.New("timeout")
	look()
	d.err = ErrRejected
	look()
	look()
	if want := []string{"GitHub token expires on 12 January 2027", "GitHub token rejected"}; !reflect.DeepEqual(d.sent, want) {
		t.Fatalf("after it expired: sent %q, want %q", d.sent, want)
	}
	d.secret, d.err, d.until = "b", nil, now.Add(400*24*time.Hour)
	look()
	d.err = ErrRejected
	look()
	if len(d.sent) != 3 || d.sent[2] != "GitHub token rejected" {
		t.Errorf("the next token rejected: sent %q", d.sent)
	}
}

func TestSwitchingTheMessageOnAnnouncesAProblemThatStillStands(t *testing.T) {
	store := memory{}
	d := &desk{secret: "a", at: now, err: ErrRejected}
	off := d.watch(store)
	off.Send = nil
	off.Look(context.Background())
	d.watch(store).Look(context.Background())
	if len(d.sent) != 1 {
		t.Errorf("sent %q, want one message", d.sent)
	}
}

func TestGitHubReadsTheExpirationHeader(t *testing.T) {
	for header, want := range map[string]time.Time{
		"":                          {},
		"2027-01-04 08:30:00 UTC":   time.Date(2027, 1, 4, 8, 30, 0, 0, time.UTC),
		"2027-01-04 08:30:00 +0200": time.Date(2027, 1, 4, 6, 30, 0, 0, time.UTC),
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/rate_limit" || r.Header.Get("Authorization") != "Bearer tok" {
				t.Errorf("asked %s with %q", r.URL.Path, r.Header.Get("Authorization"))
			}
			if header != "" {
				w.Header().Set("GitHub-Authentication-Token-Expiration", header)
			}
		}))
		got, err := github(srv.URL)(context.Background(), "tok")
		srv.Close()
		if err != nil || !got.Equal(want) {
			t.Errorf("%q: got %v, %v, want %v", header, got, err, want)
		}
	}
}

func TestDockerHubSendsTheLogin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != "alice" || p != "to:ken" {
			t.Errorf("login = %q %q", u, p)
		}
	}))
	defer srv.Close()
	if _, err := dockerHub(srv.URL)(context.Background(), "alice:to:ken"); err != nil {
		t.Error(err)
	}
}

func TestOnlyAnUnauthorizedAnswerRejectsAToken(t *testing.T) {
	for status, rejected := range map[int]bool{401: true, 403: false, 429: false, 500: false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		for name, ask := range map[string]Ask{"github": github(srv.URL), "dockerhub": dockerHub(srv.URL)} {
			_, err := ask(context.Background(), "a:b")
			if err == nil || errors.Is(err, ErrRejected) != rejected {
				t.Errorf("%s, HTTP %d: err = %v, want rejected = %v", name, status, err, rejected)
			}
		}
		srv.Close()
	}
}
