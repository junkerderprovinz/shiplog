package vulns

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"
)

const (
	feedTTL   = 24 * time.Hour
	feedRetry = time.Hour
)

// feed keeps a public list that is read whole once a day, so the requests say
// nothing about what runs here. While it cannot be read, the last copy stands.
type feed[T any] struct {
	name   string
	file   string
	fetch  func(context.Context, *http.Client) (T, error)
	client *http.Client
	now    func() time.Time

	mu     sync.Mutex
	loaded bool
	next   time.Time
	list   T
}

type feedFile[T any] struct {
	At   time.Time `json:"at"`
	List T         `json:"list"`
}

func newFeed[T any](name, file string, fetch func(context.Context, *http.Client) (T, error)) *feed[T] {
	return &feed[T]{name: name, file: file, fetch: fetch, client: &http.Client{Timeout: 30 * time.Second}, now: time.Now}
}

func (f *feed[T]) get(ctx context.Context) T {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.loaded {
		f.loaded = true
		f.load()
	}
	if f.now().Before(f.next) {
		return f.list
	}
	list, err := f.fetch(ctx, f.client)
	if err != nil {
		log.Printf("shiplog: could not read %s: %v", f.name, err)
		f.next = f.now().Add(feedRetry)
		return f.list
	}
	f.list, f.next = list, f.now().Add(feedTTL)
	if b, err := json.Marshal(feedFile[T]{At: f.now(), List: list}); err == nil {
		_ = writeFile(f.file, b)
	}
	return f.list
}

func (f *feed[T]) load() {
	b, err := os.ReadFile(f.file)
	if err != nil {
		return
	}
	var kept feedFile[T]
	if json.Unmarshal(b, &kept) == nil {
		f.list, f.next = kept.List, kept.At.Add(feedTTL)
	}
}

func getJSON(ctx context.Context, client *http.Client, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "shiplog")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d", url, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxRecord)).Decode(out)
}
