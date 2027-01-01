package vulns

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/junkerderprovinz/shiplog/internal/model"
)

// lifecycleServer answers like endoflife.date for Debian, Ubuntu and Alpine.
func lifecycleServer(t *testing.T) *Lifecycle {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := map[string]string{
			"/debian/":       `{"result":{"releases":[{"name":"13","eolFrom":"2030-06-30"},{"name":"12","eolFrom":"2026-12-31"}]}}`,
			"/ubuntu/":       `{"result":{"releases":[{"name":"22.04","eolFrom":"2027-01-01"},{"name":"27.04","eolFrom":null}]}}`,
			"/alpine-linux/": `{"result":{"releases":[{"name":"3.22","eolFrom":"2027-05-01"},{"name":"3.20","eolFrom":"2026-04-01"}]}}`,
		}[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	l := NewLifecycle(srv.URL+"/", t.TempDir())
	l.now = func() time.Time { return time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) }
	return l
}

func TestABaseSystemEndsOnTheDayItsUpdatesStop(t *testing.T) {
	l := lifecycleServer(t)
	for release, want := range map[string]string{
		"Debian 12":    "2026-12-31",
		"Debian 13":    "",
		"Alpine 3.20":  "2026-04-01",
		"Alpine 3.22":  "",
		"Ubuntu 22.04": "2027-01-01",
		"Ubuntu 27.04": "",
		"Debian 99":    "",
	} {
		if got := l.Ended(context.Background(), release); got != want {
			t.Errorf("Ended(%q) = %q, want %q", release, got, want)
		}
	}
}

func TestTheBaseSystemComesFromTheDistributionsPackages(t *testing.T) {
	for want, eco := range map[string]string{
		"Debian 12": "Debian:12", "Ubuntu 24.04": "Ubuntu:24.04:LTS", "Ubuntu 25.10": "Ubuntu:25.10", "Alpine 3.22": "Alpine:v3.22", "": "PyPI",
	} {
		if got := baseSystem([]Package{{Ecosystem: "npm", Name: "left-pad"}, {Ecosystem: eco, Name: "x"}}); got != want {
			t.Errorf("baseSystem(%q) = %q, want %q", eco, got, want)
		}
	}
}

func TestAnImageOnAnEndedBaseSystemSaysSo(t *testing.T) {
	c := model.Container{ID: "c1", Repo: "docker.io/library/app", Digest: oldSBOM}
	v := newChecker(t, registryWithBoth(), &fakeContainers{}).WithLifecycle(lifecycleServer(t)).Check(context.Background(), c, "")
	if v.Base != "Debian 12" || v.BaseEnded != "2026-12-31" {
		t.Errorf("base = %q, ended = %q; want Debian 12 and 2026-12-31", v.Base, v.BaseEnded)
	}
	v = newChecker(t, registryWithBoth(), &fakeContainers{}).Check(context.Background(), c, "")
	if v.Base != "" || v.BaseEnded != "" {
		t.Errorf("without the dates: base = %q, ended = %q; want neither", v.Base, v.BaseEnded)
	}
}

func TestTheSystemPackagesNameTheBaseSystemToo(t *testing.T) {
	ctr := &fakeContainers{files: map[string]string{
		"/etc/os-release":       "ID=alpine\nVERSION_ID=3.20.3\n",
		"/lib/apk/db/installed": "P:musl\nV:1.2.5-r0\no:musl\n\n",
	}}
	v := newChecker(t, &fakeRegistry{}, ctr).WithLifecycle(lifecycleServer(t)).Check(context.Background(), model.Container{ID: "c1", IsLocal: true}, "")
	if v.Base != "Alpine 3.20" || v.BaseEnded != "2026-04-01" {
		t.Errorf("Check = %+v, want Alpine 3.20 ended on 2026-04-01", v)
	}
}
