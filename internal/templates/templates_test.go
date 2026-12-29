package templates

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProjectPages(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "my-Dozzle.xml",
		`<?xml version="1.0"?><Container version="2"><Name>Dozzle</Name><Project>https://github.com/amir20/dozzle</Project></Container>`)
	write(t, dir, "my-Plex.xml",
		`<?xml version="1.0"?><Container version="2"><Name>plex</Name><Project>https://www.plex.tv/</Project></Container>`)
	write(t, dir, "my-Broken.xml", `<Container><Name>Broken`)
	write(t, dir, "my-NoProject.xml", `<Container version="2"><Name>NoProject</Name></Container>`)
	write(t, dir, "notes.txt", `not a template`)

	pages := ProjectPages(dir)
	if got := pages["dozzle"]; got != "https://github.com/amir20/dozzle" {
		t.Fatalf("dozzle = %q", got)
	}
	if got := pages["plex"]; got != "https://www.plex.tv/" {
		t.Fatalf("plex = %q (non-GitHub URLs are included; sources decides)", got)
	}
	if _, ok := pages["broken"]; ok {
		t.Fatal("malformed template must be skipped")
	}
	if _, ok := pages["noproject"]; ok {
		t.Fatal("template without <Project> must be skipped")
	}
}

func TestProjectPages_MissingDir(t *testing.T) {
	if pages := ProjectPages(filepath.Join(t.TempDir(), "nope")); pages != nil {
		t.Fatalf("missing dir must yield nil, got %v", pages)
	}
}

func TestTemplateURLs(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "my-OpenCloud.xml",
		`<?xml version="1.0"?><Container version="2"><Name>OpenCloud</Name><TemplateURL>https://raw.githubusercontent.com/junkerderprovinz/unraid-apps/main/opencloud/opencloud.xml</TemplateURL></Container>`)
	write(t, dir, "my-Manual.xml", `<Container version="2"><Name>Manual</Name></Container>`)
	write(t, dir, "my-Broken.xml", `<Container><Name>Broken`)

	urls := TemplateURLs(dir)
	if got := urls["opencloud"]; got != "https://raw.githubusercontent.com/junkerderprovinz/unraid-apps/main/opencloud/opencloud.xml" {
		t.Fatalf("opencloud = %q", got)
	}
	if _, ok := urls["manual"]; ok {
		t.Fatal("template without <TemplateURL> must be skipped")
	}
	if _, ok := urls["broken"]; ok {
		t.Fatal("malformed template must be skipped")
	}
}

const nextcloudTemplate = `<?xml version="1.0"?>
<Container version="2">
  <Name>Nextcloud</Name>
  <Repository>lscr.io/linuxserver/nextcloud:latest</Repository>
  <Registry>https://hub.docker.com/r/linuxserver/nextcloud/</Registry>
  <Config Name="Repository mirror" Target="/x" Default="" Mode="rw" Type="Path">/mnt/user/x</Config>
</Container>
`

func TestRepositoryReadsTheTemplatesImage(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "my-Nextcloud.xml", nextcloudTemplate)
	got, err := Folder(dir).Repository("Nextcloud")
	if err != nil || got != "lscr.io/linuxserver/nextcloud:latest" {
		t.Fatalf("Repository = %q, %v", got, err)
	}
	if _, err := Folder(dir).Repository("Missing"); err == nil {
		t.Fatal("a container without a template must be an error")
	}
}

func TestSetRepositoryChangesOnlyTheImage(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "my-Nextcloud.xml", nextcloudTemplate)
	const ref = "lscr.io/linuxserver/nextcloud:latest@sha256:aaaa"
	if err := Folder(dir).SetRepository("Nextcloud", ref); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "my-Nextcloud.xml"))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(nextcloudTemplate, "nextcloud:latest</Repository>", "nextcloud:latest@sha256:aaaa</Repository>", 1)
	if string(got) != want {
		t.Errorf("template =\n%s\nwant\n%s", got, want)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("the directory holds %d files, want the template alone", len(entries))
	}
}

func TestSetRepositoryEscapesTheReference(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "my-Web.xml", `<Container><Name>Web</Name><Repository>nginx</Repository></Container>`)
	if err := Folder(dir).SetRepository("Web", "a&b<c"); err != nil {
		t.Fatal(err)
	}
	if got, err := Folder(dir).Repository("Web"); err != nil || got != "a&b<c" {
		t.Fatalf("Repository after setting = %q, %v", got, err)
	}
}

func TestSetRepositoryRefusesATemplateWithoutAnImage(t *testing.T) {
	dir := t.TempDir()
	const plain = `<Container><Name>Web</Name></Container>`
	write(t, dir, "my-Web.xml", plain)
	if err := Folder(dir).SetRepository("Web", "nginx"); err == nil {
		t.Fatal("want an error")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "my-Web.xml")); string(got) != plain {
		t.Errorf("template changed to %s", got)
	}
}

func TestTemplateURLs_MissingDir(t *testing.T) {
	if urls := TemplateURLs(filepath.Join(t.TempDir(), "nope")); urls != nil {
		t.Fatalf("missing dir must yield nil, got %v", urls)
	}
}

func TestOptionsReadsTheConfigEntriesOfAContainersTemplate(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "my-Nextcloud.xml", `<?xml version="1.0"?>
<Container version="2">
  <Name>Nextcloud</Name>
  <TemplateURL>https://raw.githubusercontent.com/someone/templates/main/nextcloud.xml</TemplateURL>
  <Config Name="WebUI" Target="443" Default="443" Mode="tcp" Type="Port" Display="always">8443</Config>
  <Config Name="Data" Target="/data" Default="" Mode="rw" Type="Path" Display="always">/mnt/user/nextcloud</Config>
  <Config Name="Time zone" Target="TZ" Type="Variable">Europe/Berlin</Config>
</Container>`)
	url, opts, err := Folder(dir).Options("Nextcloud")
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://raw.githubusercontent.com/someone/templates/main/nextcloud.xml" {
		t.Errorf("url = %q", url)
	}
	want := []Option{{Name: "WebUI", Type: "Port", Target: "443"}, {Name: "Data", Type: "Path", Target: "/data"}, {Name: "Time zone", Type: "Variable", Target: "TZ"}}
	if !reflect.DeepEqual(opts, want) {
		t.Errorf("options = %+v, want %+v", opts, want)
	}
	if _, _, err := Folder(dir).Options("Missing"); err == nil {
		t.Error("a container without a template gives no error")
	}
}

func TestCompareNamesWhatTheNewerTemplateAddsDropsAndKeeps(t *testing.T) {
	mine := []Option{{Name: "WebUI", Type: "Port", Target: "443"}, {Name: "Old cache", Type: "Path", Target: "/cache"}, {Name: "TZ", Type: "Variable", Target: "TZ"}}
	ca := []Option{{Name: "Web UI", Type: "Port", Target: "443"}, {Name: "TZ", Type: "Variable", Target: "TZ"}, {Name: "Redis host", Type: "Variable", Target: "REDIS_HOST"}, {Name: "GPU", Type: "Device", Target: "/dev/dri"}}
	added, gone, same := Compare(mine, ca)
	if want := []Option{{Name: "Redis host", Type: "Variable", Target: "REDIS_HOST"}, {Name: "GPU", Type: "Device", Target: "/dev/dri"}}; !reflect.DeepEqual(added, want) {
		t.Errorf("added = %+v, want %+v", added, want)
	}
	if want := []Option{{Name: "Old cache", Type: "Path", Target: "/cache"}}; !reflect.DeepEqual(gone, want) {
		t.Errorf("gone = %+v, want %+v", gone, want)
	}
	if want := []Option{{Name: "WebUI", Type: "Port", Target: "443"}, {Name: "TZ", Type: "Variable", Target: "TZ"}}; !reflect.DeepEqual(same, want) {
		t.Errorf("same = %+v, want %+v", same, want)
	}
	if a, g, s := Compare(mine, mine); len(a) != 0 || len(g) != 0 || !reflect.DeepEqual(s, mine) {
		t.Errorf("the same template differs: %+v, %+v, %+v", a, g, s)
	}
}

func TestCompareTakesAPathWithAClosingSlashAsTheSame(t *testing.T) {
	mine := []Option{{Name: "Shares", Type: "Path", Target: "/mnt/user"}, {Name: "Root", Type: "Path", Target: "/"}, {Name: "Prefix", Type: "Variable", Target: "PREFIX"}}
	ca := []Option{{Name: "File path", Type: "Path", Target: "/mnt/user/"}, {Name: "Other prefix", Type: "Variable", Target: "PREFIX/"}}
	added, gone, same := Compare(mine, ca)
	if want := ca[1:]; !reflect.DeepEqual(added, want) {
		t.Errorf("added = %+v, want %+v", added, want)
	}
	if want := mine[1:]; !reflect.DeepEqual(gone, want) {
		t.Errorf("gone = %+v, want %+v", gone, want)
	}
	if want := mine[:1]; !reflect.DeepEqual(same, want) {
		t.Errorf("same = %+v, want %+v", same, want)
	}
}

func TestCompareNamesARepeatedOptionOnce(t *testing.T) {
	ts := Option{Name: "Old port", Type: "Port", Target: "15636"}
	_, gone, _ := Compare([]Option{ts, ts, ts}, nil)
	if want := []Option{ts}; !reflect.DeepEqual(gone, want) {
		t.Errorf("gone = %+v, want %+v", gone, want)
	}
}

func TestCompareLeavesOutTheVariableCAAddsOnInstall(t *testing.T) {
	mine := []Option{{Name: "TailScale Fallback State Directory", Type: "Variable", Target: "CA_TS_FALLBACK_DIR"}}
	if added, gone, same := Compare(mine, nil); len(added)+len(gone)+len(same) != 0 {
		t.Errorf("CA's own variable shows up: %+v, %+v, %+v", added, gone, same)
	}
}

func TestLinksOpenATemplateAndItsHistory(t *testing.T) {
	for _, c := range []struct{ url, view, history string }{
		{
			"https://raw.githubusercontent.com/someone/templates/main/apps/nextcloud.xml",
			"https://github.com/someone/templates/blob/main/apps/nextcloud.xml",
			"https://github.com/someone/templates/commits/main/apps/nextcloud.xml",
		},
		{
			"https://raw.githubusercontent.com/someone/templates/refs/heads/main/my%20app.xml?token=abc",
			"https://github.com/someone/templates/blob/refs/heads/main/my%20app.xml",
			"https://github.com/someone/templates/commits/refs/heads/main/my%20app.xml",
		},
		{
			"https://github.com/someone/templates/raw/main/nextcloud.xml",
			"https://github.com/someone/templates/blob/main/nextcloud.xml",
			"https://github.com/someone/templates/commits/main/nextcloud.xml",
		},
		{
			"https://raw.githubusercontent.com/someone/templates/master/nextcloud.xml",
			"https://github.com/someone/templates/blob/master/nextcloud.xml",
			"https://github.com/someone/templates/commits/HEAD/nextcloud.xml",
		},
		{
			"https://raw.githubusercontent.com/someone/templates/refs/heads/master/nextcloud.xml",
			"https://github.com/someone/templates/blob/refs/heads/master/nextcloud.xml",
			"https://github.com/someone/templates/commits/HEAD/nextcloud.xml",
		},
		{
			"https://raw.githubusercontent.com/someone/templates//tmp/GitHub/repositoryClone/someone/templates/apps/redis.xml",
			"https://github.com/someone/templates/blob/HEAD/apps/redis.xml",
			"https://github.com/someone/templates/commits/HEAD/apps/redis.xml",
		},
		{"https://gitlab.com/someone/templates/-/raw/main/app.xml", "https://gitlab.com/someone/templates/-/raw/main/app.xml", ""},
		{"https://raw.githubusercontent.com/someone/templates", "https://raw.githubusercontent.com/someone/templates", ""},
		{"javascript:alert(1)", "", ""},
		{"/boot/config/plugins/community.applications/private/app.xml", "", ""},
		{"", "", ""},
	} {
		if view, history := Links(c.url); view != c.view || history != c.history {
			t.Errorf("Links(%q) = %q, %q, want %q, %q", c.url, view, history, c.view, c.history)
		}
	}
}

func TestOptionsFindTheTemplateInAnotherCase(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "my-nextcloud.xml", `<?xml version="1.0"?><Container version="2"><Name>nextcloud</Name><TemplateURL>https://example.org/nextcloud.xml</TemplateURL></Container>`)
	if u, _, err := Folder(dir).Options("Nextcloud"); err != nil || u != "https://example.org/nextcloud.xml" {
		t.Errorf("Options(Nextcloud) = %q, %v", u, err)
	}
	if _, _, err := Folder(dir).Options("Next"); err == nil {
		t.Error("a container without a template must be an error")
	}
}

func TestOptionsRefusesANameThatLeavesTheFolder(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "templates")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "x.xml", `<?xml version="1.0"?><Container version="2"><TemplateURL>https://example.org/x.xml</TemplateURL></Container>`)
	if _, _, err := Folder(sub).Options("x/../../x"); err == nil {
		t.Error("a name with a path in it must be refused")
	}
}
