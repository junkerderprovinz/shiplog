package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/junkerderprovinz/shiplog/internal/templates"
)

const nextcloudURL = "https://raw.githubusercontent.com/someone/templates/main/nextcloud.xml"

type fakeTemplates map[string][]templates.Option

func (f fakeTemplates) Options(name string) (string, []templates.Option, error) {
	opts, ok := f[name]
	if !ok {
		return "", nil, errors.New("no template")
	}
	if name == "Mine" {
		return "", opts, nil
	}
	return nextcloudURL, opts, nil
}

type fakeCATemplates map[string][]templates.Option

func (f fakeCATemplates) TemplateOptions(url string) ([]templates.Option, bool) {
	opts, ok := f[url]
	return opts, ok
}

type templateBody struct {
	Added, Gone   []templates.Option
	View, History string
}

func templateGET(t *testing.T, a *API, name string) (*httptest.ResponseRecorder, templateBody) {
	t.Helper()
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/template/"+name, nil))
	var body templateBody
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%v: %s", err, rec.Body)
		}
	}
	return rec, body
}

func TestTheTemplateRouteNamesWhatCAsNewerTemplateChanged(t *testing.T) {
	mine := []templates.Option{{Name: "WebUI", Type: "Port", Target: "443"}, {Name: "Old cache", Type: "Path", Target: "/cache"}}
	ca := []templates.Option{{Name: "Web UI", Type: "Port", Target: "443"}, {Name: "Redis host", Type: "Variable", Target: "REDIS_HOST"}}
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithTemplates(
		fakeTemplates{"Nextcloud": mine, "Mine": mine},
		fakeCATemplates{nextcloudURL: ca},
	)
	rec, body := templateGET(t, a, "Nextcloud")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if want := []templates.Option{{Name: "Redis host", Type: "Variable", Target: "REDIS_HOST"}}; !reflect.DeepEqual(body.Added, want) {
		t.Errorf("added = %+v, want %+v", body.Added, want)
	}
	if want := []templates.Option{{Name: "Old cache", Type: "Path", Target: "/cache"}}; !reflect.DeepEqual(body.Gone, want) {
		t.Errorf("gone = %+v, want %+v", body.Gone, want)
	}

	// A template without a URL and a container without a template have nothing
	// to say.
	for _, name := range []string{"Mine", "Nobody"} {
		if rec, _ := templateGET(t, a, name); rec.Code != http.StatusNoContent {
			t.Errorf("%s: status %d: %s", name, rec.Code, rec.Body)
		}
	}
}

func TestWithoutTemplatesThereIsNoTemplateRoute(t *testing.T) {
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "")
	if rec, _ := templateGET(t, a, "Nextcloud"); rec.Code == http.StatusOK || rec.Code == http.StatusNoContent {
		t.Errorf("status %d", rec.Code)
	}
}

func TestTheTemplateRouteLinksATemplateWithNothingToCompare(t *testing.T) {
	opts := []templates.Option{{Name: "WebUI", Type: "Port", Target: "443"}}
	for name, ca := range map[string]fakeCATemplates{
		"CA lists the same options": {nextcloudURL: opts},
		"CA does not list it":       {},
	} {
		a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithTemplates(fakeTemplates{"Nextcloud": opts}, ca)
		rec, body := templateGET(t, a, "Nextcloud")
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d: %s", name, rec.Code, rec.Body)
			continue
		}
		want := templateBody{
			View:    "https://github.com/someone/templates/blob/main/nextcloud.xml",
			History: "https://github.com/someone/templates/commits/main/nextcloud.xml",
		}
		if !reflect.DeepEqual(body, want) {
			t.Errorf("%s: body = %+v, want %+v", name, body, want)
		}
	}
}
