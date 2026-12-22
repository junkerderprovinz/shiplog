package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/junkerderprovinz/shiplog/internal/model"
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

// fakeCATemplates is CA's feed, nil before the first one is fetched.
type fakeCATemplates map[string][]templates.Option

func (f fakeCATemplates) TemplateOptions(url string) (opts []templates.Option, listed, known bool) {
	opts, listed = f[url]
	return opts, listed, f != nil
}

type templateBody struct {
	Added, Gone, Same []templates.Option
	View, History     string
	Result            string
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
	if want := mine[:1]; !reflect.DeepEqual(body.Same, want) {
		t.Errorf("same = %+v, want %+v", body.Same, want)
	}

	if body.Result != "changed" {
		t.Errorf("result = %q, want changed", body.Result)
	}

	if rec, _ := templateGET(t, a, "Nobody"); rec.Code != http.StatusNoContent {
		t.Errorf("a container without a template: status %d: %s", rec.Code, rec.Body)
	}
}

func TestTheTemplateRouteSaysThatATemplateOfOnesOwnHasNoCounterpart(t *testing.T) {
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithTemplates(
		fakeTemplates{"Mine": {{Name: "WebUI", Type: "Port", Target: "443"}}}, fakeCATemplates{})
	rec, body := templateGET(t, a, "Mine")
	if want := (templateBody{Result: "none"}); rec.Code != http.StatusOK || !reflect.DeepEqual(body, want) {
		t.Errorf("status %d, body = %+v, want %+v", rec.Code, body, want)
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
	for name, c := range map[string]struct {
		ca     fakeCATemplates
		result string
		same   []templates.Option
	}{
		"CA lists the same options": {fakeCATemplates{nextcloudURL: opts}, "same", opts},
		"CA does not list it":       {fakeCATemplates{}, "none", nil},
		"CA's feed is not here yet": {nil, "", nil},
	} {
		a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithTemplates(fakeTemplates{"Nextcloud": opts}, c.ca)
		rec, body := templateGET(t, a, "Nextcloud")
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d: %s", name, rec.Code, rec.Body)
			continue
		}
		want := templateBody{
			View:    "https://github.com/someone/templates/blob/main/nextcloud.xml",
			History: "https://github.com/someone/templates/commits/main/nextcloud.xml",
			Result:  c.result,
			Same:    c.same,
		}
		if !reflect.DeepEqual(body, want) {
			t.Errorf("%s: body = %+v, want %+v", name, body, want)
		}
	}
}

func TestTheListMarksAContainerWhoseTemplateInCAHasNewOptions(t *testing.T) {
	port := templates.Option{Name: "WebUI", Type: "Port", Target: "443"}
	variable := templates.Option{Name: "Redis host", Type: "Variable", Target: "REDIS_HOST"}
	label := templates.Option{Name: "Icon", Type: "Label", Target: "homepage.icon"}
	for name, c := range map[string]struct {
		mine, ca []templates.Option
		want     bool
	}{
		"a new variable":         {[]templates.Option{port}, []templates.Option{port, variable}, true},
		"the same options":       {[]templates.Option{port}, []templates.Option{port}, false},
		"only labels are new":    {[]templates.Option{port}, []templates.Option{port, label}, false},
		"only the copy has more": {[]templates.Option{port, variable}, []templates.Option{port}, false},
		"CA does not list it":    {[]templates.Option{port}, nil, false},
	} {
		ca := fakeCATemplates{}
		if c.ca != nil {
			ca[nextcloudURL] = c.ca
		}
		src := fakeSource{rows: []model.UpdateStatus{{Container: model.Container{Name: "Nextcloud"}}, {Container: model.Container{Name: "Nobody"}}}}
		a := New(src, &fakeOverrides{}, &fakeRefresher{}, "").WithTemplates(fakeTemplates{"Nextcloud": c.mine}, ca)
		rec := httptest.NewRecorder()
		a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/containers", nil))
		var rows []struct {
			Container   model.Container
			TemplateNew bool `json:"template_new"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || len(rows) != 2 {
			t.Fatalf("%s: %v: %s", name, err, rec.Body)
		}
		if rows[0].Container.Name != "Nextcloud" || rows[0].TemplateNew != c.want || rows[1].TemplateNew {
			t.Errorf("%s: rows = %+v, want the first marked %v", name, rows, c.want)
		}
	}
}
