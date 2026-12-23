package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/shiplog/internal/tokens"
)

func TestTheTokenStatesAreServed(t *testing.T) {
	a := New(nil, nil, nil, "").WithTokens(func(context.Context) []tokens.State {
		return []tokens.State{{ID: "github", State: "rejected"}}
	})
	rr := httptest.NewRecorder()
	a.Handler().ServeHTTP(rr, httptest.NewRequest("GET", "/api/tokens", nil))
	if got := strings.TrimSpace(rr.Body.String()); rr.Code != 200 || got != `{"tokens":[{"id":"github","state":"rejected"}]}` {
		t.Errorf("got %d %s", rr.Code, got)
	}
}
