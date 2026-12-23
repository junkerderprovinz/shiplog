// Package api serves the engine's REST endpoints and the embedded status page.
package api

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strings"
	"time"

	kitnotify "github.com/junkerderprovinz/parleyport/kit/notify"
	"github.com/junkerderprovinz/parleyport/kit/status"

	"github.com/junkerderprovinz/shiplog/internal/changelog"
	"github.com/junkerderprovinz/shiplog/internal/model"
	"github.com/junkerderprovinz/shiplog/internal/notify"
	"github.com/junkerderprovinz/shiplog/internal/plugins"
	"github.com/junkerderprovinz/shiplog/internal/publicnet"
	"github.com/junkerderprovinz/shiplog/internal/sources"
	"github.com/junkerderprovinz/shiplog/internal/store"
	"github.com/junkerderprovinz/shiplog/internal/templates"
	"github.com/junkerderprovinz/shiplog/internal/tokens"
)

//go:embed status.html
var statusHTML string

// logoSVG is the light variant of the ShipLog mark, which reads on the dark
// status page.
//
//go:embed logo.svg
var logoSVG []byte

// Icon is the ShipLog mark as the fortress status and the other members
// carry it.
var Icon, _ = status.IconFromSVG(logoSVG)

var statusTmpl = template.Must(template.New("status").Parse(statusHTML))

// StatusSource is the read side of the store the API exposes.
type StatusSource interface {
	List() ([]model.UpdateStatus, error)
	Get(id string) (model.UpdateStatus, error)
}

// Refresher triggers an out-of-band sweep (the engine).
type Refresher interface {
	Refresh()
}

// OverrideStore reads and writes the user's changelog-source overrides and
// manual unmaintained-suppressions.
type OverrideStore interface {
	SourceOverrides() (map[string]string, error)
	SetSourceOverride(repo, source string) error
	DeleteSourceOverride(repo string) error
	SuppressedUnmaintained() (map[string]bool, error)
	SuppressUnmaintained(repo string) error
	UnsuppressUnmaintained(repo string) error
}

// ContainerLister reads the containers as Docker sees them (the Docker client).
type ContainerLister interface {
	List(ctx context.Context) ([]model.Container, error)
}

// Messenger delivers an event to the configured notification channels.
type Messenger interface {
	Send(ctx context.Context, e kitnotify.Event) error
}

// API bundles the HTTP handlers.
type API struct {
	src    StatusSource
	ovr    OverrideStore
	ref    Refresher
	docker ContainerLister
	msg    Messenger
	// verify reports whether a GitHub source repo exists and whether the check
	// was conclusive.
	verify func(ctx context.Context, source string) (exists, checked bool)
	// verifyFile names what is wrong with a changelog file URL, or returns ""
	// when the file reads fine or the check was inconclusive.
	verifyFile func(ctx context.Context, url string) (problem string)
	fortress   status.Source
	guards     GuardLister
	backup     func() bool
	door       Door
	hub        func(context.Context) bool
	channels   Channels
	openRouter *openRouterRoutes
	tokens     TokenWatch
	plugins    PluginScanner
	mine       TemplateReader
	caTmpl     CATemplates
	hints      HiddenHints
}

// New builds the API. ghToken, if set, is used to check a manual source repo
// against the GitHub API.
func New(src StatusSource, ovr OverrideStore, ref Refresher, ghToken string) *API {
	a := &API{src: src, ovr: ovr, ref: ref}
	a.verify = func(ctx context.Context, source string) (bool, bool) {
		return verifyGitHubRepo(ctx, ghToken, source)
	}
	a.verifyFile = func(ctx context.Context, url string) string {
		return verifyChangelogFile(ctx, publicnet.Client(10*time.Second), url)
	}
	return a
}

// PluginScanner reads where the installed Unraid plugins stand, as
// plugins.Scanner does.
type PluginScanner interface {
	Scan() ([]plugins.Plugin, error)
}

// WithPlugins enables /api/plugins, which lists the installed Unraid plugins
// and the updates Unraid's last plugin check found for them.
func (a *API) WithPlugins(s PluginScanner) *API {
	a.plugins = s
	return a
}

func (a *API) listPlugins(w http.ResponseWriter, _ *http.Request) {
	ps, err := a.plugins.Scan()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, ps)
}

// TemplateReader reads a container's installed template, as
// templates.Folder does.
type TemplateReader interface {
	Options(name string) (string, []templates.Option, error)
}

// CATemplates gives the options of the template Community Applications lists
// at a URL, as cafeed.Cache does.
type CATemplates interface {
	TemplateOptions(templateURL string) (opts []templates.Option, listed, known bool)
}

// HiddenHints keeps which options no longer mark their container, as
// store.Store does.
type HiddenHints interface {
	TemplateOptions() (map[string]store.TemplateOptions, error)
	HideOptions(name string, keys []string) error
}

// WithTemplates links each container's template in the list, compares the
// installed copy with the newer one CA lists at the same URL, and enables
// /api/template-hidden, which hides the hint about the new options.
func (a *API) WithTemplates(mine TemplateReader, ca CATemplates, hidden HiddenHints) *API {
	a.mine, a.caTmpl, a.hints = mine, ca, hidden
	return a
}

// templateInfo is a container's template in /api/containers. Result tells how
// the installed copy compares with CA's: "changed", "same", "none" when CA has
// no options to compare it with, or empty while CA's feed is not at hand.
type templateInfo struct {
	Result  string             `json:"result,omitempty"`
	Added   []templates.Option `json:"added,omitempty"`
	Gone    []templates.Option `json:"gone,omitempty"`
	Same    []templates.Option `json:"same,omitempty"`
	View    string             `json:"view,omitempty"`
	History string             `json:"history,omitempty"`
}

// listRow is a container in /api/containers. TemplateNew marks one whose
// template in CA has options the installed copy lacks, TemplateHidden one where
// the user hid that hint and no further option came since.
type listRow struct {
	model.UpdateStatus
	Template       *templateInfo `json:"template,omitempty"`
	TemplateNew    bool          `json:"template_new,omitempty"`
	TemplateHidden bool          `json:"template_hidden,omitempty"`
}

// templateOf returns nil for a container without a template.
func (a *API) templateOf(name string) *templateInfo {
	url, mine, err := a.mine.Options(name)
	if err != nil {
		return nil
	}
	var info templateInfo
	info.View, info.History = templates.Links(url)
	if ca, listed, known := a.caTmpl.TemplateOptions(url); listed {
		info.Added, info.Gone, info.Same = templates.Compare(mine, ca)
		info.Result = "changed"
		if len(info.Added)+len(info.Gone) == 0 {
			info.Result = "same"
		}
	} else if known {
		info.Result = "none"
	}
	return &info
}

// newKeys names the options that mark the container.
func (t *templateInfo) newKeys() []string {
	var keys []string
	for _, o := range templates.WithoutLabels(t.Added) {
		keys = append(keys, o.Key())
	}
	return keys
}

type templateHiddenReq struct {
	Name string `json:"name"`
}

// setTemplateHidden hides the hint about the options a container's template
// has gained so far (PUT) or shows it again (DELETE).
func (a *API) setTemplateHidden(w http.ResponseWriter, r *http.Request) {
	var req templateHiddenReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	t := a.templateOf(name)
	if t == nil {
		http.Error(w, "that container has no template", http.StatusNotFound)
		return
	}
	var keys []string
	if r.Method == http.MethodPut {
		keys = t.newKeys()
	}
	if err := a.hints.HideOptions(name, keys); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"hidden": len(keys) > 0})
}

// WithUpdateCheck enables /api/applied, which reads the containers from docker
// and reports an update that did not take through msg.
func (a *API) WithUpdateCheck(docker ContainerLister, msg Messenger) *API {
	a.docker, a.msg = docker, msg
	return a
}

// verifyChangelogFile fetches the file once. A server error, a rate limit or a
// network failure does not block a save, an address inside does.
func verifyChangelogFile(ctx context.Context, client *http.Client, url string) string {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	resp, err := client.Do(req)
	if errors.Is(err, publicnet.ErrPrivate) {
		return publicnet.ErrPrivate.Error()
	}
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return "that file was not found, check the URL"
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return ""
	case resp.StatusCode != http.StatusOK:
		return fmt.Sprintf("that file could not be read (HTTP %d)", resp.StatusCode)
	case changelog.IsWebPage(resp.Header.Get("Content-Type")):
		return "that URL returns a web page, not the file itself; use the link to the raw file"
	}
	return ""
}

// TokenWatch knows the state of the saved tokens and checks a typed one.
type TokenWatch interface {
	Look(ctx context.Context) []tokens.State
	Check(ctx context.Context, id, secret string) (tokens.State, bool)
}

// WithTokens serves /api/tokens, whose answers never carry a token itself.
func (a *API) WithTokens(w TokenWatch) *API {
	a.tokens = w
	return a
}

func (a *API) listTokens(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"tokens": a.tokens.Look(r.Context())})
}

func (a *API) checkToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID     string `json:"id"`
		Secret string `json:"secret"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req)
	state, known := a.tokens.Check(r.Context(), req.ID, req.Secret)
	if err != nil || !known {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

// verifyGitHubRepo checks a normalized "https://github.com/owner/repo" source.
// Anything but a 200 or 404 leaves checked false, so a rate limit or network
// error does not block a save.
func verifyGitHubRepo(ctx context.Context, token, source string) (exists, checked bool) {
	path := strings.TrimPrefix(source, "https://github.com/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return false, false
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+parts[0]+"/"+parts[1], nil)
	if err != nil {
		return false, false
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, false
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, true
	case http.StatusNotFound:
		return false, true
	default:
		return false, false
	}
}

// Handler returns the routed http.Handler.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/containers", a.listJSON)
	mux.HandleFunc("GET /api/container/{id}", a.oneJSON)
	mux.HandleFunc("POST /api/refresh", a.refresh)
	mux.HandleFunc("GET /api/applied", a.applied)
	mux.HandleFunc("GET /api/overrides", a.listOverrides)
	mux.HandleFunc("PUT /api/override", a.setOverride)
	mux.HandleFunc("DELETE /api/override", a.deleteOverride)
	mux.HandleFunc("GET /api/unmaintained-suppressions", a.listSuppressions)
	mux.HandleFunc("PUT /api/unmaintained-suppression", a.setSuppression)
	mux.HandleFunc("DELETE /api/unmaintained-suppression", a.deleteSuppression)
	mux.HandleFunc("GET /api/guards", a.listGuards)
	mux.HandleFunc("GET /api/notify-hub", a.notifyHub)
	if a.tokens != nil {
		mux.HandleFunc("GET /api/tokens", a.listTokens)
		mux.HandleFunc("POST /api/tokens/check", a.checkToken)
	}
	if a.mine != nil {
		mux.HandleFunc("PUT /api/template-hidden", a.setTemplateHidden)
		mux.HandleFunc("DELETE /api/template-hidden", a.setTemplateHidden)
	}
	if a.plugins != nil {
		mux.HandleFunc("GET /api/plugins", a.listPlugins)
	}
	if a.channels != nil {
		mux.HandleFunc("GET /api/notify", a.listChannels)
		mux.HandleFunc("PUT /api/notify", a.replaceChannels)
		mux.HandleFunc("POST /api/notify/test", a.testChannel)
	}
	if a.openRouter != nil {
		a.openRouter.routes(mux)
	}
	if a.fortress != nil {
		h := status.Handler(a.fortress, fromSocket)
		mux.Handle("GET "+status.StatusPath, h)
		mux.Handle("GET "+status.LogPath, h)
	}
	if a.door != nil {
		mux.HandleFunc("GET /api/fortress", a.fortressState)
		mux.HandleFunc("POST /api/fortress/join", a.fortressJoin)
		mux.HandleFunc("POST /api/fortress/leave", a.fortressStep(a.door.Leave))
		mux.HandleFunc("POST /api/fortress/out", a.fortressStep(a.door.StepOut))
		mux.HandleFunc("POST /api/fortress/rejoin", a.fortressStep(a.door.Rejoin))
		mux.HandleFunc("DELETE /api/fortress/members/{id}", a.fortressRemove)
		mux.HandleFunc("GET /api/fortress/members/{id}/status", a.fortressMemberStatus)
	}
	mux.HandleFunc("GET /logo.svg", a.logo)
	mux.HandleFunc("GET /", a.statusPage)
	return mux
}

func (a *API) logo(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(logoSVG)
}

func (a *API) listJSON(w http.ResponseWriter, _ *http.Request) {
	sts, err := a.src.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var kept map[string]store.TemplateOptions
	if a.hints != nil {
		// A failed read shows a hidden hint again at worst.
		kept, _ = a.hints.TemplateOptions()
	}
	rows := make([]listRow, len(sts))
	for i, st := range sts {
		rows[i].UpdateStatus = st
		if a.mine == nil {
			continue
		}
		if t := a.templateOf(st.Container.Name); t != nil {
			hidden := kept[st.Container.Name].Hidden
			keys := t.newKeys()
			rows[i].Template = t
			rows[i].TemplateNew = slices.ContainsFunc(keys, func(k string) bool { return !slices.Contains(hidden, k) })
			rows[i].TemplateHidden = len(keys) > 0 && !rows[i].TemplateNew
		}
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) oneJSON(w http.ResponseWriter, r *http.Request) {
	st, err := a.src.Get(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *API) refresh(w http.ResponseWriter, _ *http.Request) {
	a.ref.Refresh()
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write([]byte(`{"status":"sweep triggered"}`))
}

// applied reports whether the named container runs digest. The Docker tab asks
// once Unraid's update window is done, because Unraid's update script exits 0
// even when the pull fails or the container is not recreated.
func (a *API) applied(w http.ResponseWriter, r *http.Request) {
	if a.docker == nil {
		http.Error(w, "update check not available", http.StatusNotImplemented)
		return
	}
	name, digest := r.URL.Query().Get("name"), r.URL.Query().Get("digest")
	if name == "" || digest == "" {
		http.Error(w, "name and digest are required", http.StatusBadRequest)
		return
	}
	cs, err := a.docker.List(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	ok := false
	for _, c := range cs {
		if c.Name == name && c.HasDigest(digest) {
			ok = true
			break
		}
	}
	a.ref.Refresh()
	if !ok && a.msg != nil {
		_ = a.msg.Send(r.Context(), notify.NotApplied(name))
	}
	writeJSON(w, http.StatusOK, map[string]bool{"applied": ok})
}

func (a *API) listOverrides(w http.ResponseWriter, _ *http.Request) {
	m, err := a.ovr.SourceOverrides()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if m == nil {
		m = map[string]string{}
	}
	writeJSON(w, http.StatusOK, m)
}

type overrideReq struct {
	Repo   string `json:"repo"`
	Source string `json:"source"`
}

// setOverride records a manual changelog source, a GitHub repo or a file, for
// an image repo and refreshes, so the changelog does not wait for the poll
// interval.
func (a *API) setOverride(w http.ResponseWriter, r *http.Request) {
	var req overrideReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	repo := strings.TrimSpace(req.Repo)
	if repo == "" {
		http.Error(w, "repo is required", http.StatusBadRequest)
		return
	}
	source, file, ok := sources.NormalizeSource(req.Source)
	if !ok {
		http.Error(w, "source must be a GitHub repo (owner/repo) or the URL of a changelog file", http.StatusBadRequest)
		return
	}
	if file {
		if err := publicnet.Check(source); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// A clear 404 catches a typo at save time.
		if a.verifyFile != nil {
			if problem := a.verifyFile(r.Context(), source); problem != "" {
				http.Error(w, problem, http.StatusBadRequest)
				return
			}
		}
	} else if a.verify != nil {
		if exists, checked := a.verify(r.Context(), source); checked && !exists {
			http.Error(w, "that GitHub repo was not found, check the owner/repo", http.StatusBadRequest)
			return
		}
	}
	if err := a.ovr.SetSourceOverride(repo, source); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.ref.Refresh()
	writeJSON(w, http.StatusOK, map[string]string{"repo": repo, "source": source})
}

// deleteOverride takes the repo from ?repo= or a JSON body.
func (a *API) deleteOverride(w http.ResponseWriter, r *http.Request) {
	repo := strings.TrimSpace(r.URL.Query().Get("repo"))
	if repo == "" {
		var req overrideReq
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req)
		repo = strings.TrimSpace(req.Repo)
	}
	if repo == "" {
		http.Error(w, "repo is required", http.StatusBadRequest)
		return
	}
	if err := a.ovr.DeleteSourceOverride(repo); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.ref.Refresh()
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"override cleared"}`))
}

func (a *API) listSuppressions(w http.ResponseWriter, _ *http.Request) {
	m, err := a.ovr.SuppressedUnmaintained()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if m == nil {
		m = map[string]bool{}
	}
	writeJSON(w, http.StatusOK, m)
}

type suppressionReq struct {
	Repo string `json:"repo"`
}

// setSuppression silences the Unmaintained verdict for an image repo.
func (a *API) setSuppression(w http.ResponseWriter, r *http.Request) {
	var req suppressionReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	repo := strings.TrimSpace(req.Repo)
	if repo == "" {
		http.Error(w, "repo is required", http.StatusBadRequest)
		return
	}
	if err := a.ovr.SuppressUnmaintained(repo); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.ref.Refresh()
	writeJSON(w, http.StatusOK, map[string]string{"repo": repo})
}

// deleteSuppression takes the repo from ?repo= or a JSON body.
func (a *API) deleteSuppression(w http.ResponseWriter, r *http.Request) {
	repo := strings.TrimSpace(r.URL.Query().Get("repo"))
	if repo == "" {
		var req suppressionReq
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req)
		repo = strings.TrimSpace(req.Repo)
	}
	if repo == "" {
		http.Error(w, "repo is required", http.StatusBadRequest)
		return
	}
	if err := a.ovr.UnsuppressUnmaintained(repo); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.ref.Refresh()
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"suppression cleared"}`))
}

type pageData struct {
	Statuses []model.UpdateStatus
	Count    int
	Updates  int
	Mono     bool
	// Proxy is the plugin's proxy that fetched the page, empty when the page
	// comes straight from the engine. CSRF is Unraid's token for the writes the
	// page sends back through it.
	Proxy string
	CSRF  string
}

func (a *API) statusPage(w http.ResponseWriter, r *http.Request) {
	// The catch-all pattern also matches unknown paths.
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	rows, err := a.src.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	updates := 0
	for _, s := range rows {
		if s.HasUpdate() {
			updates++
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = statusTmpl.Execute(w, pageData{
		Statuses: rows,
		Count:    len(rows),
		Updates:  updates,
		Mono:     r.URL.Query().Get("mono") == "1",
		Proxy:    r.Header.Get("X-ShipLog-Proxy"),
		CSRF:     r.Header.Get("X-ShipLog-CSRF"),
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
