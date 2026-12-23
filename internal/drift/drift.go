// Package drift announces the options that templates in Community Applications
// gain after ShipLog first saw them.
package drift

import (
	"context"
	"log"
	"slices"
	"time"

	"github.com/junkerderprovinz/shiplog/internal/notify"
	"github.com/junkerderprovinz/shiplog/internal/store"
	"github.com/junkerderprovinz/shiplog/internal/templates"
)

type (
	// Reader reads a container's installed template, as templates.Folder does.
	Reader interface {
		Options(name string) (string, []templates.Option, error)
	}
	// Catalog gives the options of the template CA lists at a URL, as
	// cafeed.Cache does.
	Catalog interface {
		TemplateOptions(templateURL string) (opts []templates.Option, listed, known bool)
	}
	// Store keeps the options seen and hidden so far.
	Store interface {
		TemplateOptions() (map[string]store.TemplateOptions, error)
		SeeOptions(name string, keys []string) error
	}
)

// Watch compares the installed templates with CA's after every sweep.
type Watch struct {
	Mine  Reader
	CA    Catalog
	Store Store
	// Send is nil while the message is switched off. The options are kept all
	// the same, so switching it on announces later ones only.
	Send func(ctx context.Context, ts []notify.NewerTemplate) error
}

// sendTimeout bounds the message of a look whose engine is stopping.
const sendTimeout = 30 * time.Second

// Look announces, once and in one message, each option that the templates of
// the named containers gained in CA and the installed copies lack.
func (w *Watch) Look(ctx context.Context, names []string) {
	kept, err := w.Store.TemplateOptions()
	if err != nil {
		log.Printf("shiplog: newer templates not checked: %v", err)
		return
	}
	var found []notify.NewerTemplate
	for _, name := range names {
		url, mine, err := w.Mine.Options(name)
		if err != nil {
			continue
		}
		ca, listed, _ := w.CA.TemplateOptions(url)
		if !listed {
			continue
		}
		was := kept[name]
		seen := append([]string{}, was.Seen...)
		for _, o := range ca {
			if k := o.Key(); !slices.Contains(seen, k) {
				seen = append(seen, k)
			}
		}
		if was.Seen != nil && len(seen) == len(was.Seen) {
			continue
		}
		// Kept before the message goes out: a channel that fails would
		// otherwise make the others repeat it after every sweep.
		if err := w.Store.SeeOptions(name, seen); err != nil {
			log.Printf("shiplog: newer template not announced: %v", err)
			continue
		}
		if was.Seen == nil {
			continue
		}
		added, _, _ := templates.Compare(mine, ca)
		fresh := slices.DeleteFunc(templates.WithoutLabels(added), func(o templates.Option) bool {
			return slices.Contains(was.Seen, o.Key()) || slices.Contains(was.Hidden, o.Key())
		})
		if len(fresh) > 0 {
			_, history := templates.Links(url)
			found = append(found, notify.NewerTemplate{Name: name, Options: fresh, Link: history})
		}
	}
	if w.Send == nil || len(found) == 0 {
		return
	}
	// A settings save cancels ctx, and these options count as seen by now.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancel()
	if err := w.Send(ctx, found); err != nil {
		log.Printf("shiplog: newer template notify failed: %v", err)
	}
}
