package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/junkerderprovinz/shiplog/internal/model"
	"github.com/junkerderprovinz/shiplog/internal/store"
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

type listedRow struct {
	Container   model.Container
	Template    *templateBody
	TemplateNew bool `json:"template_new"`
	Hidden      bool `json:"template_hidden"`
}

type fakeHidden map[string][]string

func (f fakeHidden) TemplateOptions() (map[string]store.TemplateOptions, error) {
	out := map[string]store.TemplateOptions{}
	for name, keys := range f {
		out[name] = store.TemplateOptions{Hidden: keys}
	}
	return out, nil
}

func (f fakeHidden) HideOptions(name string, keys []string) error {
	f[name] = keys
	return nil
}

func listed(t *testing.T, mine fakeTemplates, ca fakeCATemplates, name string) listedRow {
	t.Helper()
	src := fakeSource{rows: []model.UpdateStatus{{Container: model.Container{Name: name}}}}
	a := New(src, &fakeOverrides{}, &fakeRefresher{}, "")
	if mine != nil {
		a = a.WithTemplates(mine, ca, fakeHidden{})
	}
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/containers", nil))
	var rows []listedRow
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || len(rows) != 1 || rows[0].Container.Name != name {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	return rows[0]
}

func TestTheListComparesATemplateWithCAs(t *testing.T) {
	mine := []templates.Option{{Name: "WebUI", Type: "Port", Target: "443"}, {Name: "Old cache", Type: "Path", Target: "/cache"}}
	ca := []templates.Option{{Name: "Web UI", Type: "Port", Target: "443"}, {Name: "Redis host", Type: "Variable", Target: "REDIS_HOST"}}
	const view, history = "https://github.com/someone/templates/blob/main/nextcloud.xml", "https://github.com/someone/templates/commits/main/nextcloud.xml"
	for name, c := range map[string]struct {
		container string
		ca        fakeCATemplates
		want      *templateBody
	}{
		"CA's has other options":    {"Nextcloud", fakeCATemplates{nextcloudURL: ca}, &templateBody{Result: "changed", Added: ca[1:], Gone: mine[1:], Same: mine[:1], View: view, History: history}},
		"CA lists the same options": {"Nextcloud", fakeCATemplates{nextcloudURL: mine}, &templateBody{Result: "same", Same: mine, View: view, History: history}},
		"CA does not list it":       {"Nextcloud", fakeCATemplates{}, &templateBody{Result: "none", View: view, History: history}},
		"CA's feed is not here yet": {"Nextcloud", nil, &templateBody{View: view, History: history}},
		"a template of one's own":   {"Mine", fakeCATemplates{}, &templateBody{Result: "none"}},
		"no template":               {"Nobody", fakeCATemplates{}, nil},
	} {
		if got := listed(t, fakeTemplates{"Nextcloud": mine, "Mine": mine}, c.ca, c.container).Template; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: template = %+v, want %+v", name, got, c.want)
		}
	}
	if got := listed(t, nil, nil, "Nextcloud").Template; got != nil {
		t.Errorf("without a template folder: template = %+v", got)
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
		if got := listed(t, fakeTemplates{"Nextcloud": c.mine}, ca, "Nextcloud").TemplateNew; got != c.want {
			t.Errorf("%s: marked = %v, want %v", name, got, c.want)
		}
	}
}

func TestAHiddenHintComesBackWithTheNextNewOption(t *testing.T) {
	port := templates.Option{Name: "WebUI", Type: "Port", Target: "443"}
	redis := templates.Option{Name: "Redis host", Type: "Variable", Target: "REDIS_HOST"}
	lang := templates.Option{Name: "Language", Type: "Variable", Target: "LANG"}
	ca := fakeCATemplates{nextcloudURL: {port, redis}}
	src := fakeSource{rows: []model.UpdateStatus{{Container: model.Container{Name: "Nextcloud"}}}}
	h := New(src, &fakeOverrides{}, &fakeRefresher{}, "").
		WithTemplates(fakeTemplates{"Nextcloud": {port}}, ca, fakeHidden{}).Handler()
	call := func(method, body string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/api/template-hidden", strings.NewReader(body)))
		return rec.Code
	}
	check := func(when string, marked, hidden bool) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/containers", nil))
		var rows []listedRow
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || len(rows) != 1 {
			t.Fatalf("%s: %v, %s", when, err, rec.Body)
		}
		if r := rows[0]; r.TemplateNew != marked || r.Hidden != hidden || len(r.Template.Added) == 0 {
			t.Errorf("%s: marked %v, hidden %v, template %+v", when, r.TemplateNew, r.Hidden, r.Template)
		}
	}
	const nextcloud = `{"name":"Nextcloud"}`
	check("at first", true, false)
	if code := call(http.MethodPut, nextcloud); code != http.StatusOK {
		t.Fatalf("hide = %d", code)
	}
	check("hidden", false, true)
	ca[nextcloudURL] = []templates.Option{port, redis, lang}
	check("with another option", true, false)
	call(http.MethodPut, nextcloud)
	check("hidden again", false, true)
	if code := call(http.MethodDelete, nextcloud); code != http.StatusOK {
		t.Fatalf("show = %d", code)
	}
	check("shown again", true, false)
	for body, want := range map[string]int{`{"name":" "}`: http.StatusBadRequest, `nonsense`: http.StatusBadRequest, `{"name":"Nobody"}`: http.StatusNotFound} {
		if code := call(http.MethodPut, body); code != want {
			t.Errorf("PUT %s = %d, want %d", body, code, want)
		}
	}
}
