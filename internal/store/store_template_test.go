package store_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/junkerderprovinz/shiplog/internal/store"
)

func TestTheHiddenAndTheSeenOptionsOfATemplateSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []error{
		s.HideOptions("nextcloud", []string{"variable\x00REDIS_HOST"}),
		s.SeeOptions("nextcloud", []string{"port\x00443", "variable\x00REDIS_HOST"}),
		s.SeeOptions("mariadb", []string{}),
		s.HideOptions("plex", []string{"path\x00/transcode"}),
		s.HideOptions("plex", nil),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	_ = s.Close()
	if s, err = store.Open(path); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	got, err := s.TemplateOptions()
	want := map[string]store.TemplateOptions{
		"nextcloud": {Hidden: []string{"variable\x00REDIS_HOST"}, Seen: []string{"port\x00443", "variable\x00REDIS_HOST"}},
		"mariadb":   {Seen: []string{}},
		"plex":      {},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("options = %#v, %v, want %#v", got, err, want)
	}
}
