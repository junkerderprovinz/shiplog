package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/shiplog/internal/tokens"
)

type tokenDesk struct{}

func (tokenDesk) Look(context.Context) []tokens.State {
	return []tokens.State{{ID: "github", State: "rejected"}}
}

func (tokenDesk) Check(_ context.Context, id, secret string) (tokens.State, bool) {
	if secret != "typed" {
		return tokens.State{ID: id, State: "rejected"}, true
	}
	return tokens.State{ID: id, State: "valid"}, id == "github"
}

func TestTheTokenStatesAreServed(t *testing.T) {
	h := New(nil, nil, nil, "").WithTokens(tokenDesk{}).Handler()
	for _, tc := range []struct {
		method, path, body string
		code               int
		want               string
	}{
		{"GET", "/api/tokens", "", 200, `{"tokens":[{"id":"github","state":"rejected"}]}`},
		{"POST", "/api/tokens/check", `{"id":"github","secret":"typed"}`, 200, `{"id":"github","state":"valid"}`},
		{"POST", "/api/tokens/check", `{"id":"gitlab","secret":"typed"}`, 400, `{"error":"invalid"}`},
		{"POST", "/api/tokens/check", `{`, 400, `{"error":"invalid"}`},
	} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if got := strings.TrimSpace(rr.Body.String()); rr.Code != tc.code || got != tc.want {
			t.Errorf("%s %s %s: got %d %s, want %d %s", tc.method, tc.path, tc.body, rr.Code, got, tc.code, tc.want)
		}
	}
}
