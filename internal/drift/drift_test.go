package drift_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/junkerderprovinz/shiplog/internal/drift"
	"github.com/junkerderprovinz/shiplog/internal/notify"
	"github.com/junkerderprovinz/shiplog/internal/store"
	"github.com/junkerderprovinz/shiplog/internal/templates"
)

const url = "https://raw.githubusercontent.com/someone/templates/main/nextcloud.xml"

var (
	port  = templates.Option{Name: "WebUI", Type: "Port", Target: "443"}
	redis = templates.Option{Name: "Redis host", Type: "Variable", Target: "REDIS_HOST"}
	lang  = templates.Option{Name: "Language", Type: "Variable", Target: "LANG"}
	cache = templates.Option{Name: "Cache", Type: "Path", Target: "/cache"}
	label = templates.Option{Name: "Icon", Type: "Label", Target: "homepage.icon"}
)

// world is a server with one container, Nextcloud, and CA's feed.
type world struct {
	mine, ca []templates.Option
	listed   bool
	known    bool
	kept     map[string]store.TemplateOptions
	sent     [][]notify.NewerTemplate
}

func (w *world) Options(name string) (string, []templates.Option, error) {
	if name != "Nextcloud" {
		return "", nil, errors.New("no template")
	}
	return url, w.mine, nil
}

func (w *world) TemplateOptions() (map[string]store.TemplateOptions, error) { return w.kept, nil }

func (w *world) SeeOptions(name string, keys []string) error {
	o := w.kept[name]
	o.Seen = keys
	w.kept[name] = o
	return nil
}

type catalog struct{ w *world }

func (c catalog) TemplateOptions(string) ([]templates.Option, bool, bool) {
	return c.w.ca, c.w.listed, c.w.known
}

func (w *world) look(on bool) {
	watch := drift.Watch{Mine: w, CA: catalog{w}, Store: w}
	if on {
		watch.Send = func(_ context.Context, ts []notify.NewerTemplate) error {
			w.sent = append(w.sent, ts)
			return nil
		}
	}
	watch.Look(context.Background(), []string{"Nextcloud", "Composed"})
}

func newWorld() *world {
	return &world{mine: []templates.Option{port}, ca: []templates.Option{port, redis}, listed: true, known: true,
		kept: map[string]store.TemplateOptions{}}
}

func message(opts ...templates.Option) [][]notify.NewerTemplate {
	return [][]notify.NewerTemplate{{{Name: "Nextcloud", Options: opts,
		Link: "https://github.com/someone/templates/commits/main/nextcloud.xml"}}}
}

func TestOnlyAnOptionThatComesAfterTheFirstLookIsAnnouncedAndOnlyOnce(t *testing.T) {
	w := newWorld()
	w.look(true)
	if w.sent != nil {
		t.Fatalf("the first look announced %v", w.sent)
	}
	w.ca = append(w.ca, lang)
	w.look(true)
	w.look(true)
	if want := message(lang); !reflect.DeepEqual(w.sent, want) {
		t.Errorf("sent = %v, want %v", w.sent, want)
	}
}

func TestOptionsThatCameWhileTheMessagesWereOffStayQuiet(t *testing.T) {
	w := newWorld()
	w.look(false)
	w.ca = append(w.ca, lang)
	w.look(false)
	w.look(true)
	if w.sent != nil {
		t.Errorf("switching the messages on announced %v", w.sent)
	}
}

func TestAnOptionThatLeavesCAAndReturnsIsNotAnnouncedAgain(t *testing.T) {
	w := newWorld()
	w.look(true)
	w.ca = []templates.Option{port}
	w.look(true)
	w.ca = []templates.Option{port, redis}
	w.look(true)
	if w.sent != nil {
		t.Errorf("sent = %v", w.sent)
	}
}

func TestLabelsHiddenOptionsAndThoseTheCopyHasAreNotAnnounced(t *testing.T) {
	w := newWorld()
	w.look(true)
	w.kept["Nextcloud"] = store.TemplateOptions{Seen: w.kept["Nextcloud"].Seen, Hidden: []string{cache.Key()}}
	w.mine = append(w.mine, lang)
	w.ca = append(w.ca, lang, label, cache)
	w.look(true)
	if w.sent != nil {
		t.Errorf("sent = %v", w.sent)
	}
}

// Without the feed, or while CA does not list the template, a first look
// would take an empty template for the state to compare later ones with.
func TestALookWithoutCAsTemplateDoesNotCount(t *testing.T) {
	for name, gone := range map[string]func(*world){
		"no feed":    func(w *world) { w.ca, w.listed, w.known = nil, false, false },
		"not listed": func(w *world) { w.ca, w.listed = nil, false },
	} {
		w := newWorld()
		ca := w.ca
		gone(w)
		w.look(true)
		w.ca, w.listed, w.known = ca, true, true
		w.look(true)
		if w.sent != nil {
			t.Errorf("%s: sent = %v", name, w.sent)
		}
	}
}
