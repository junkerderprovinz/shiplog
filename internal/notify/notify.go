// Package notify sends ShipLog's messages to the channels the user keeps in
// notify.json, and builds that file once from the settings ShipLog read from
// its environment before.
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	kit "github.com/junkerderprovinz/parleyport/kit/notify"
	"github.com/junkerderprovinz/parleyport/kit/notify/legacy"

	"github.com/junkerderprovinz/shiplog/internal/model"
	"github.com/junkerderprovinz/shiplog/internal/templates"
)

const source = "ShipLog"

// Load reads the channels from path. When there is no such file yet, it builds
// them from the old settings in env, saves them to path and reports migrated.
// A file that does not parse is left as it is and returned as an error. An
// empty path builds the channels from env and saves nothing.
func Load(path string, env map[string]string) (channels []kit.Channel, migrated bool, err error) {
	if path == "" {
		return legacy.FromEnv(env), false, nil
	}
	b, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(b, &channels); err != nil {
			return nil, false, fmt.Errorf("read %s: %w", path, err)
		}
		return channels, false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, false, err
	}
	channels = legacy.FromEnv(env)
	if channels == nil {
		channels = []kit.Channel{}
	}
	if err := save(path, channels); err != nil {
		return nil, false, err
	}
	return channels, true, nil
}

// save writes through a temporary file, so a crash never leaves half a file
// that would stop every channel.
func save(path string, channels []kit.Channel) error {
	b, err := json.MarshalIndent(channels, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".notify-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Notifier sends ShipLog's events. A nil *Notifier sends nothing. One from
// Open also keeps the channels the settings page edits, so a saved change
// sends at once.
type Notifier struct {
	path string
	opt  kit.Options
	hub  *Hub

	mu   sync.Mutex
	list []kit.Channel
	d    *kit.Dispatcher
}

// Open keeps channels in path, which Replace writes. An empty path keeps
// them in memory alone.
func Open(path string, channels []kit.Channel, opt kit.Options) (*Notifier, error) {
	opt.Source = source
	d, err := kit.NewDispatcher(channels, opt)
	if err != nil {
		return nil, err
	}
	return &Notifier{path: path, opt: opt, list: channels, d: d}, nil
}

// Public returns the channels with every secret masked.
func (n *Notifier) Public() []kit.Channel {
	n.mu.Lock()
	defer n.mu.Unlock()
	return public(n.list)
}

func public(list []kit.Channel) []kit.Channel {
	if out := kit.Redacted(list); out != nil {
		return out
	}
	return []kit.Channel{}
}

// Replace saves next in place of the channels, after putting back the
// secrets Public masked. A list that does not validate leaves everything as
// it was and comes back as kit.Problems.
func (n *Notifier) Replace(next []kit.Channel) ([]kit.Channel, error) {
	if n.path == "" {
		return nil, errors.New("notify: no file to keep the channels in")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	list := kit.Merge(next, n.list)
	d, err := kit.NewDispatcher(list, n.opt)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []kit.Channel{}
	}
	if err := save(n.path, list); err != nil {
		return nil, err
	}
	n.list, n.d = list, d
	return public(list), nil
}

// Test sends a test message once to ch as the settings page has it, saved
// or not, with the saved secrets of a channel whose address is unchanged.
func (n *Notifier) Test(ctx context.Context, ch kit.Channel) kit.Result {
	n.mu.Lock()
	ch = kit.Merge([]kit.Channel{ch}, n.list)[0]
	d := n.d
	n.mu.Unlock()
	return d.Test(ctx, ch, kit.Event{Kind: "test", Severity: kit.SeverityInfo,
		Title: "ShipLog test", Body: "ShipLog can reach this channel."})
}

// New returns a Notifier for channels, or nil when none is switched on.
func New(channels []kit.Channel, opt kit.Options) (*Notifier, error) {
	on := false
	for _, c := range channels {
		on = on || c.Enabled
	}
	if !on {
		return nil, nil
	}
	return Open("", channels, opt)
}

// Notify announces a newly sighted update or an app that is no longer
// maintained.
func (n *Notifier) Notify(ctx context.Context, st model.UpdateStatus) error {
	return n.Send(ctx, update(st))
}

// NotifyBatch announces the updates one sweep found together. Each update is
// offered to a TollRoll of the fortress first, with its own key, since it
// keeps one open message per update until Resolve closes it. What no TollRoll
// takes goes to the own channels, as one message when there are several.
func (n *Notifier) NotifyBatch(ctx context.Context, sts []model.UpdateStatus) error {
	if n == nil || len(sts) == 0 {
		return nil
	}
	var left []model.UpdateStatus
	for _, st := range sts {
		if n.hub == nil || !n.hub.Take(ctx, update(st)) {
			left = append(left, st)
		}
	}
	switch len(left) {
	case 0:
		return nil
	case 1:
		return n.deliver(ctx, update(left[0]))
	}
	return n.deliver(ctx, Batch(left))
}

// Send delivers e to every channel that takes it. The error names each
// channel that failed, with its secrets taken out.
func (n *Notifier) Send(ctx context.Context, e kit.Event) error {
	if n == nil || n.hub != nil && n.hub.Take(ctx, e) {
		return nil
	}
	return n.deliver(ctx, e)
}

// deliver sends e to the own channels only.
func (n *Notifier) deliver(ctx context.Context, e kit.Event) error {
	n.mu.Lock()
	d := n.d
	n.mu.Unlock()
	if d == nil {
		return nil
	}
	var errs []error
	for _, r := range d.Send(ctx, e) {
		if !r.OK() {
			errs = append(errs, fmt.Errorf("%s: %w", r.Channel, r.Err))
		}
	}
	return errors.Join(errs...)
}

// Resolve tells the hub that the update st offered is applied, so the
// message about it is over. ShipLog's own channels hear nothing of it.
func (n *Notifier) Resolve(ctx context.Context, st model.UpdateStatus) {
	if n != nil && n.hub != nil {
		n.hub.Resolve(ctx, updateKey(st))
	}
}

// Summary is the message after an auto-update run.
func Summary(text, html string, failed bool) kit.Event {
	sev := kit.SeveritySuccess
	if failed {
		sev = kit.SeverityFailure
	}
	return kit.Event{Kind: "autoupdate.run", Severity: sev, Title: "ShipLog update", Body: text, HTML: html}
}

// NotApplied reports an update after which the container still runs the old
// image.
func NotApplied(name string) kit.Event {
	return kit.Event{
		Kind: "update.not_applied", Severity: kit.SeverityFailure,
		Title: name + ": the update did not apply",
		Body:  "The container still runs the old image.",
		HTML:  fmt.Sprintf("🚢 <b>ShipLog</b> · <b>%s</b>: the update did not apply, the container still runs the old image", esc(name)),
	}
}

func update(st model.UpdateStatus) kit.Event {
	name, link := st.Container.Name, st.Link()
	var e kit.Event
	if st.Unmaintained {
		reason := st.UnmaintainedReason
		if reason == "" {
			reason = "no longer maintained"
		}
		e = kit.Event{Kind: "app.unmaintained", Severity: kit.SeverityWarning,
			Title: name + ": no longer maintained", Body: reason,
			HTML: fmt.Sprintf("🚢 <b>ShipLog</b> · <b>%s</b>: no longer maintained (%s)", esc(name), esc(reason))}
	} else {
		from, to := st.Container.Tag, st.Target()
		risk := strings.ToUpper(string(st.Risk))
		e = kit.Event{Kind: "update.available", Severity: severity(st.Risk), Title: name + ": update available", Key: updateKey(st)}
		if to == "" {
			e.Body = fmt.Sprintf("New image for %s (risk: %s)", from, risk)
			e.HTML = fmt.Sprintf("🚢 <b>ShipLog</b> · <b>%s</b>: new image for <code>%s</code> (risk: %s)", esc(name), esc(from), esc(risk))
		} else {
			e.Body = fmt.Sprintf("%s → %s (risk: %s)", from, to, risk)
			e.HTML = fmt.Sprintf("🚢 <b>ShipLog</b> · <b>%s</b>: update <code>%s</code> → <code>%s</code> (risk: %s)",
				esc(name), esc(from), esc(to), esc(risk))
		}
		if note := st.Vulns.Note(true); note != "" {
			e.Body += " · " + note
			e.HTML += " · " + esc(note)
		}
	}
	if link != "" {
		e.Link = link
		e.HTML += `<br/><a href="` + esc(link) + `">` + esc(link) + `</a>`
	}
	return e
}

// Batch is one message for several updates, the riskiest first. It takes
// the severity of the riskiest, so a channel that sends only problems carries
// it whenever one of them is a problem.
func Batch(sts []model.UpdateStatus) kit.Event {
	sts = slices.Clone(sts)
	sort.SliceStable(sts, func(i, j int) bool {
		if sts[i].Risk != sts[j].Risk {
			return sts[i].Risk.MoreSevere(sts[j].Risk)
		}
		return strings.ToLower(sts[i].Container.Name) < strings.ToLower(sts[j].Container.Name)
	})
	head := fmt.Sprintf("%d updates available", len(sts))
	e := kit.Event{Kind: "update.batch", Severity: severity(sts[0].Risk), Title: head}
	var t, h []string
	for _, st := range sts {
		name, from, to := st.Container.Name, st.Container.Tag, st.Target()
		risk := strings.ToUpper(string(st.Risk))
		var tl, hl string
		if to == "" {
			tl = fmt.Sprintf("%s: new image for %s (%s)", name, from, risk)
			hl = fmt.Sprintf("<b>%s</b>: new image for <code>%s</code> (%s)", esc(name), esc(from), esc(risk))
		} else {
			tl = fmt.Sprintf("%s: %s → %s (%s)", name, from, to, risk)
			hl = fmt.Sprintf("<b>%s</b>: <code>%s</code> → <code>%s</code> (%s)", esc(name), esc(from), esc(to), esc(risk))
		}
		if note := st.Vulns.Note(true); note != "" {
			tl += " · " + note
			hl += " · " + esc(note)
		}
		if link := st.Link(); link != "" {
			hl += ` · <a href="` + esc(link) + `">changelog</a>`
		}
		t, h = append(t, tl), append(h, "• "+hl)
	}
	e.Body = strings.Join(t, "\n")
	e.HTML = "🚢 <b>ShipLog</b> · " + esc(head) + "<br/>" + strings.Join(h, "<br/>")
	return e
}

// NewerTemplate is a container whose template in Community Applications has
// gained options. Link leads to the template's history, where it is known.
type NewerTemplate struct {
	Name    string
	Options []templates.Option
	Link    string
}

// options lists the new options as text and as HTML.
func (t NewerTemplate) options() (text, html string) {
	var tl, hl []string
	for _, o := range t.Options {
		plain, code := o.Target, "<code>"+esc(o.Target)+"</code>"
		if o.Name != "" && o.Name != o.Target {
			plain, code = o.Name+" ("+plain+")", esc(o.Name)+" ("+code+")"
		}
		tl, hl = append(tl, plain), append(hl, code)
	}
	return strings.Join(tl, ", "), strings.Join(hl, ", ")
}

// NewerTemplates is the message about the templates one sweep found new
// options in.
func NewerTemplates(ts []NewerTemplate) kit.Event {
	e := kit.Event{Kind: "template.changed", Severity: kit.SeverityInfo}
	if len(ts) == 1 {
		t := ts[0]
		text, html := t.options()
		e.Title, e.Link = t.Name+": newer template", t.Link
		e.Body = "New options in Community Applications: " + text
		e.HTML = fmt.Sprintf("🚢 <b>ShipLog</b> · <b>%s</b>: the template in Community Applications has new options: %s", esc(t.Name), html)
		if t.Link != "" {
			e.HTML += `<br/><a href="` + esc(t.Link) + `">` + esc(t.Link) + `</a>`
		}
		return e
	}
	e.Title = fmt.Sprintf("%d containers have a newer template", len(ts))
	var body []string
	e.HTML = "🚢 <b>ShipLog</b> · " + esc(e.Title)
	for _, t := range ts {
		text, html := t.options()
		body = append(body, t.Name+": "+text)
		e.HTML += "<br/>• <b>" + esc(t.Name) + "</b>: " + html
		if t.Link != "" {
			e.HTML += ` · <a href="` + esc(t.Link) + `">history</a>`
		}
	}
	e.Body = strings.Join(body, "\n")
	return e
}

// TokenExpires is the message ahead of the day a token stops working. Page is
// where a new one is made.
func TokenExpires(name, page string, at time.Time) kit.Event {
	return token("token.expires", name+" expires on "+at.Local().Format("2 January 2006"), page,
		"Create a new one and save it in ShipLog's settings under Sources.")
}

// TokenRejected is the message about a token its provider no longer takes.
func TokenRejected(name, page string) kit.Event {
	return token("token.rejected", name+" rejected", page,
		"It may have expired or been revoked. Create a new one and save it in ShipLog's settings under Sources.")
}

func token(kind, title, page, body string) kit.Event {
	return kit.Event{
		Kind: kind, Severity: kit.SeverityWarning, Title: title, Body: body, Link: page,
		HTML: fmt.Sprintf(`🚢 <b>ShipLog</b> · <b>%s</b>: %s<br/><a href="%s">%s</a>`, esc(title), esc(body), esc(page), esc(page)),
	}
}

// maxKey is the longest key TollRoll takes.
const maxKey = 100

// updateKey names one update, so TollRoll sends a newer image of the same
// container again.
func updateKey(st model.UpdateStatus) string {
	d := strings.TrimPrefix(st.NewestDigest, "sha256:")
	if len(d) > 12 {
		d = d[:12]
	}
	k := "update:" + st.Container.Name + "@" + d
	if len(k) > maxKey {
		k = "update:" + d + "@" + st.Container.Name
		k = k[:maxKey]
	}
	return k
}

// severity follows the risk: a breaking change needs a manual migration before
// the pull, so it raises an alert rather than a warning.
func severity(r model.RiskLevel) kit.Severity {
	switch r {
	case model.RiskCritical:
		return kit.SeverityCritical
	case model.RiskHigh:
		return kit.SeverityWarning
	}
	return kit.SeverityInfo
}

func esc(s string) string { return template.HTMLEscapeString(s) }
