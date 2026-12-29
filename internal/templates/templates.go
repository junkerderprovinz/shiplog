// Package templates reads the Unraid dockerMan user templates, one XML file per
// container, for their project page and template URL, and sets the image a
// template runs. An unreadable or malformed template is skipped in a sweep, so
// it cannot break one.
package templates

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Dir is the standard dockerMan user-template directory on Unraid.
const Dir = "/boot/config/plugins/dockerMan/templates-user"

type tmpl struct {
	Name        string `xml:"Name"`
	Project     string `xml:"Project"`
	TemplateURL string `xml:"TemplateURL"`
}

// ProjectPages maps the lower-cased container name to the template's <Project>
// URL. Whether the URL can serve as a changelog source is up to package sources.
func ProjectPages(dir string) map[string]string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	pages := make(map[string]string)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".xml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var t tmpl
		if xml.Unmarshal(data, &t) != nil {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(t.Name))
		project := strings.TrimSpace(t.Project)
		if name == "" || project == "" {
			continue
		}
		pages[name] = project
	}
	return pages
}

// Folder is a directory of user templates, such as Folder(Dir).
type Folder string

// containerName is the shape Docker allows for a container name, which also
// keeps a name from a request inside the folder.
var containerName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func (f Folder) path(name string) (string, error) {
	if !containerName.MatchString(name) {
		return "", fmt.Errorf("invalid container name %q", name)
	}
	return filepath.Join(string(f), "my-"+name+".xml"), nil
}

// Repository returns the image the named container's template runs.
func (f Folder) Repository(name string) (string, error) {
	p, err := f.path(name)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	var t struct {
		Repository string `xml:"Repository"`
	}
	if err := xml.Unmarshal(data, &t); err != nil {
		return "", fmt.Errorf("template of %s: %w", name, err)
	}
	return strings.TrimSpace(t.Repository), nil
}

var repositoryElement = regexp.MustCompile(`(?s)(<Repository>)(.*?)(</Repository>)`)

// SetRepository has the named container's template run ref and leaves the rest
// of the file byte for byte as Unraid wrote it. The file is replaced in one
// rename, so a crash leaves the old template or the new one.
func (f Folder) SetRepository(name, ref string) error {
	p, err := f.path(name)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	loc := repositoryElement.FindSubmatchIndex(data)
	if loc == nil {
		return fmt.Errorf("template of %s names no repository", name)
	}
	var esc bytes.Buffer
	_ = xml.EscapeText(&esc, []byte(ref))
	out := append(append(append([]byte{}, data[:loc[4]]...), esc.Bytes()...), data[loc[5]:]...)

	tmp, err := os.CreateTemp(string(f), ".shiplog-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(out); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if fi, err := os.Stat(p); err == nil {
		_ = os.Chmod(tmp.Name(), fi.Mode().Perm())
	}
	return os.Rename(tmp.Name(), p)
}

// TemplateURLs maps the lower-cased container name to the template's
// <TemplateURL>, where Community Applications fetched it from. A 404 there means
// the app was pulled from CA or its source deleted.
func TemplateURLs(dir string) map[string]string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	urls := make(map[string]string)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".xml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var t tmpl
		if xml.Unmarshal(data, &t) != nil {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(t.Name))
		u := strings.TrimSpace(t.TemplateURL)
		if name == "" || u == "" {
			continue
		}
		urls[name] = u
	}
	return urls
}

// Option is one setting a template offers, such as a port, path or variable.
type Option struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Target string `json:"target"`
}

// Key tells options apart by their kind and target, whatever their label. Docker
// mounts /data and /data/ in the same place, so a path is cleaned first.
func (o Option) Key() string {
	kind, target := strings.ToLower(o.Type), o.Target
	if kind == "path" {
		target = path.Clean(target)
	}
	return kind + "\x00" + target
}

// find returns the path of the named container's template, whose file name may
// differ from the container's in case.
func (f Folder) find(name string) (string, error) {
	p, err := f.path(name)
	if err != nil {
		return "", err
	}
	want := filepath.Base(p)
	entries, _ := os.ReadDir(string(f))
	found := p
	for _, e := range entries {
		if e.Name() == want {
			return p, nil
		}
		if strings.EqualFold(e.Name(), want) {
			found = filepath.Join(string(f), e.Name())
		}
	}
	return found, nil
}

// Options returns the template URL of the named container's template and the
// options it holds.
func (f Folder) Options(name string) (string, []Option, error) {
	p, err := f.find(name)
	if err != nil {
		return "", nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", nil, err
	}
	var t struct {
		TemplateURL string `xml:"TemplateURL"`
		Config      []struct {
			Name   string `xml:"Name,attr"`
			Type   string `xml:"Type,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Config"`
	}
	if err := xml.Unmarshal(data, &t); err != nil {
		return "", nil, fmt.Errorf("template of %s: %w", name, err)
	}
	opts := make([]Option, 0, len(t.Config))
	for _, c := range t.Config {
		opts = append(opts, Option{Name: c.Name, Type: c.Type, Target: c.Target})
	}
	return strings.TrimSpace(t.TemplateURL), opts, nil
}

// cloneDir is where CA's crawler keeps the repositories it reads. Templates it
// listed for a while carry that path in their TemplateURL in place of a branch.
const cloneDir = "/tmp/GitHub/repositoryClone/"

// onGitHub splits the address of a raw file on GitHub into its repository and
// the file's path in it, which starts with the branch.
func onGitHub(u *url.URL) (repo, file string, ok bool) {
	p := strings.SplitN(strings.TrimPrefix(u.EscapedPath(), "/"), "/", 3)
	if len(p) < 3 {
		return "", "", false
	}
	repo, file = p[0]+"/"+p[1], p[2]
	switch strings.ToLower(u.Host) {
	case "raw.githubusercontent.com":
	case "github.com":
		if file, ok = strings.CutPrefix(file, "raw/"); !ok {
			return "", "", false
		}
	default:
		return "", "", false
	}
	if rest, cloned := strings.CutPrefix(file, cloneDir+repo+"/"); cloned {
		file = "HEAD/" + rest
	}
	return repo, file, true
}

// Links returns the web addresses of a template and of its history. A file on
// GitHub has both, one anywhere else on the web only its own address.
func Links(templateURL string) (view, history string) {
	u, err := url.Parse(templateURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", ""
	}
	repo, file, ok := onGitHub(u)
	if !ok {
		return templateURL, ""
	}
	repo = "https://github.com/" + repo
	view = repo + "/blob/" + file
	// GitHub forwards a file of a renamed branch but shows its history empty, so
	// the history of master is asked of the default branch.
	if rest, ok := strings.CutPrefix(strings.TrimPrefix(file, "refs/heads/"), "master/"); ok {
		file = "HEAD/" + rest
	}
	return view, repo + "/commits/" + file
}

// SameFile returns a key two addresses of a template on GitHub share when only
// the branch differs, or "" for a template elsewhere.
func SameFile(templateURL string) string {
	u, err := url.Parse(templateURL)
	if err != nil {
		return ""
	}
	repo, file, ok := onGitHub(u)
	if !ok {
		return ""
	}
	_, path, _ := strings.Cut(strings.TrimPrefix(file, "refs/heads/"), "/")
	return repo + "/" + path
}

// caAdds is the variable Community Applications appends to a template when it
// installs one, so no template of an author carries it.
var caAdds = Option{Type: "Variable", Target: "CA_TS_FALLBACK_DIR"}.Key()

// Compare names the options a newer template has that the installed one
// lacks, those the installed one has that the newer one dropped, and those both
// have. An option stays the same while its kind and target do, whatever its
// label.
func Compare(installed, newer []Option) (added, gone, same []Option) {
	gone = missing(installed, newer)
	return missing(newer, installed), gone, missing(installed, gone)
}

// WithoutLabels leaves the labels out of opts: dashboards read them, the app
// does not, and they would mark every container whose template gained some.
func WithoutLabels(opts []Option) []Option {
	var out []Option
	for _, o := range opts {
		if !strings.EqualFold(o.Type, "Label") {
			out = append(out, o)
		}
	}
	return out
}

// missing returns each option of from that other lacks, once.
func missing(from, other []Option) []Option {
	seen := map[string]bool{caAdds: true}
	for _, o := range other {
		seen[o.Key()] = true
	}
	var out []Option
	for _, o := range from {
		if !seen[o.Key()] {
			seen[o.Key()] = true
			out = append(out, o)
		}
	}
	return out
}
