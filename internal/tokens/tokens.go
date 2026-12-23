// Package tokens watches whether the access tokens in ShipLog's settings are
// still accepted and when they expire.
package tokens

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	kit "github.com/junkerderprovinz/parleyport/kit/notify"

	"github.com/junkerderprovinz/shiplog/internal/notify"
)

// ErrRejected is a provider's answer to a token that is wrong, revoked or
// expired.
var ErrRejected = errors.New("token rejected")

// Ask has the provider judge a token. The time is zero when the provider names
// no expiration date.
type Ask func(ctx context.Context, secret string) (time.Time, error)

// Token is one token of the settings. Page is where a new one is made.
type Token struct {
	ID, Name, Page string
	// Secret is empty while no token is set.
	Secret func() string
	Ask    Ask
}

// State is what the settings page shows of a token: "valid", "rejected" or
// "unknown" when the provider gave no usable answer.
type State struct {
	ID      string     `json:"id"`
	State   string     `json:"state"`
	Expires *time.Time `json:"expires,omitempty"`
}

// Store remembers across restarts what was announced.
type Store interface {
	GetMeta(key string) (string, error)
	SetMeta(key, value string) error
}

const (
	// fresh is how long an answer stands, and retry how soon a provider that
	// did not answer is asked again.
	fresh = 24 * time.Hour
	retry = 30 * time.Minute
	// ahead is how long before the expiration the message goes out.
	ahead = 7 * 24 * time.Hour

	askTimeout  = 10 * time.Second
	sendTimeout = 30 * time.Second
)

// Watch asks the providers about the tokens once a day.
type Watch struct {
	Tokens []Token
	Store  Store
	// Send is nil while the messages are switched off.
	Send func(context.Context, kit.Event) error

	now  func() time.Time
	mu   sync.Mutex
	kept map[string]answer
}

type answer struct {
	secret string
	state  State
	at     time.Time
}

func (a answer) stands(secret string, now time.Time) bool {
	limit := fresh
	if a.state.State == "unknown" {
		limit = retry
	}
	return a.secret == secret && now.Sub(a.at) < limit
}

// Run looks at the tokens until ctx ends.
func (w *Watch) Run(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		w.Look(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Look returns the state of every token that is set, asking the provider where
// the last answer is too old or was about another token.
func (w *Watch) Look(ctx context.Context) []State {
	states, asked := w.ask(ctx)
	for _, i := range asked {
		w.announce(ctx, w.Tokens[i], states[i])
	}
	set := []State{}
	for _, s := range states {
		if s.State != "" {
			set = append(set, s)
		}
	}
	return set
}

// Check has the provider judge a secret typed into the settings, saved or not.
// It reports false for a token it does not know.
func (w *Watch) Check(ctx context.Context, id, secret string) (State, bool) {
	for _, t := range w.Tokens {
		if t.ID == id {
			return judge(ctx, t, secret), true
		}
	}
	return State{}, false
}

// ask returns one state per token, empty where none is set, and the indexes of
// the tokens a provider was asked about.
func (w *Watch) ask(ctx context.Context) (states []State, asked []int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.kept == nil {
		w.kept = map[string]answer{}
	}
	now := w.clock()
	states = make([]State, len(w.Tokens))
	secrets := make([]string, len(w.Tokens))
	var wg sync.WaitGroup
	for i, t := range w.Tokens {
		secrets[i] = t.Secret()
		if secrets[i] == "" {
			continue
		}
		if a := w.kept[t.ID]; a.stands(secrets[i], now) {
			states[i] = a.state
			continue
		}
		asked = append(asked, i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			states[i] = judge(ctx, t, secrets[i])
		}()
	}
	wg.Wait()
	for _, i := range asked {
		w.kept[w.Tokens[i].ID] = answer{secrets[i], states[i], now}
	}
	return states, asked
}

func judge(ctx context.Context, t Token, secret string) State {
	// The settings page may be closed before the provider answers.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), askTimeout)
	defer cancel()
	until, err := t.Ask(ctx, secret)
	switch {
	case errors.Is(err, ErrRejected):
		return State{ID: t.ID, State: "rejected"}
	case err != nil:
		log.Printf("shiplog: %s not checked: %v", t.Name, err)
		return State{ID: t.ID, State: "unknown"}
	case until.IsZero():
		return State{ID: t.ID, State: "valid"}
	}
	return State{ID: t.ID, State: "valid", Expires: &until}
}

// announce sends one message ahead of the expiration and one when the provider
// rejects the token. A token that is fine clears the way for the next pair.
func (w *Watch) announce(ctx context.Context, t Token, s State) {
	if w.Send == nil || s.State == "unknown" {
		return
	}
	var mark string
	var e kit.Event
	switch {
	case s.State == "rejected":
		mark, e = "rejected", notify.TokenRejected(t.Name, t.Page)
	case s.Expires != nil && s.Expires.Sub(w.clock()) <= ahead:
		mark, e = s.Expires.UTC().Format(time.RFC3339), notify.TokenExpires(t.Name, t.Page, *s.Expires)
	}
	key := "token-notice:" + t.ID
	was, err := w.Store.GetMeta(key)
	if err != nil || was == mark {
		return
	}
	// Kept before the message goes out: a channel that fails would otherwise
	// make the others repeat it every day.
	if err := w.Store.SetMeta(key, mark); err != nil {
		log.Printf("shiplog: %s not announced: %v", t.Name, err)
		return
	}
	if mark == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancel()
	if err := w.Send(ctx, e); err != nil {
		log.Printf("shiplog: %s notify failed: %v", t.Name, err)
	}
}

func (w *Watch) clock() time.Time {
	if w.now != nil {
		return w.now()
	}
	return time.Now()
}
