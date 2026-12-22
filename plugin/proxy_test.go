package plugin

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// serveProxy runs status.php in PHP's own web server, with the engine at a TCP
// address because PHP on Windows has no unix sockets.
func serveProxy(t *testing.T, engine string) string {
	t.Helper()
	php, err := exec.LookPath("php")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("php is not installed")
		}
		t.Skip("php is not installed")
	}
	src := read(t, filepath.Join("server", "status.php"))
	for old, repl := range map[string]string{
		"CURLOPT_UNIX_SOCKET_PATH => $sock,": "",
		"'http://localhost' . $url":          "'" + engine + "' . $url",
	} {
		if !strings.Contains(src, old) {
			t.Fatalf("status.php lacks %s", old)
		}
		src = strings.Replace(src, old, repl, 1)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "status.php"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	cmd := exec.Command(php, "-S", addr, "-t", dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	for range 100 {
		if c, err := net.Dial("tcp", addr); err == nil {
			_ = c.Close()
			return "http://" + addr + "/status.php"
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("php's web server did not start")
	return ""
}

func TestTheProxySendsAnUnchangedListOnlyOnce(t *testing.T) {
	list := `[{"container":{"name":"` + strings.Repeat("planka", 5000) + `"}}]`
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, list)
	}))
	defer engine.Close()
	url := serveProxy(t, engine.URL)

	get := func(etag string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res, string(body)
	}

	first, body := get("")
	etag := first.Header.Get("ETag")
	if first.StatusCode != http.StatusOK || body != list || !first.Uncompressed || etag == "" {
		t.Fatalf("first answer: status %d, %d bytes, compressed %v, ETag %q", first.StatusCode, len(body), first.Uncompressed, etag)
	}
	if again, body := get(etag); again.StatusCode != http.StatusNotModified || body != "" {
		t.Errorf("the same list again: status %d, %d bytes", again.StatusCode, len(body))
	}
	list = `[]`
	if changed, body := get(etag); changed.StatusCode != http.StatusOK || body != list {
		t.Errorf("a changed list: status %d, body %s", changed.StatusCode, body)
	}
}
