package tokens

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// GitHub asks for the rate limit, which costs no request of the limit itself.
var GitHub = github("https://api.github.com")

// DockerHub logs in for a public image. The secret is "user:token". Docker Hub
// names no expiration date there.
var DockerHub = dockerHub("https://auth.docker.io")

func github(base string) Ask {
	return func(ctx context.Context, token string) (time.Time, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/rate_limit", nil)
		if err != nil {
			return time.Time{}, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("Authorization", "Bearer "+token)
		h, err := send(req)
		if err != nil {
			return time.Time{}, err
		}
		return expiration(h.Get("GitHub-Authentication-Token-Expiration")), nil
	}
}

func dockerHub(base string) Ask {
	return func(ctx context.Context, login string) (time.Time, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			base+"/token?service=registry.docker.io&scope=repository:library/hello-world:pull", nil)
		if err != nil {
			return time.Time{}, err
		}
		user, token, _ := strings.Cut(login, ":")
		req.SetBasicAuth(user, token)
		_, err = send(req)
		return time.Time{}, err
	}
}

func send(req *http.Request) (http.Header, error) {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		return resp.Header, nil
	case http.StatusUnauthorized:
		return nil, ErrRejected
	}
	return nil, fmt.Errorf("%s answered HTTP %d", req.URL.Host, resp.StatusCode)
}

// expiration reads GitHub's header, whose zone comes as an offset or a name.
func expiration(s string) time.Time {
	for _, layout := range []string{"2006-01-02 15:04:05 -0700", "2006-01-02 15:04:05 MST"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}
