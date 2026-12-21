package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/status"

	"github.com/junkerderprovinz/shiplog/internal/fortress"
)

type fakeDoor struct {
	state   fortress.State
	words   string
	removed string
	left    bool
	out     bool
	asked   string
	err     error
}

func (d *fakeDoor) State() fortress.State { return d.state }

func (d *fakeDoor) Enter(words string) error {
	d.words = words
	if d.err == nil {
		d.state = fortress.State{Joined: true, Device: "Tower"}
	}
	return d.err
}

func (d *fakeDoor) Remove(id string) error {
	if d.err == nil {
		d.removed = id
		d.state.RemovedMembers = append(d.state.RemovedMembers, fortress.Removed{App: "tollroll", Name: "TollRoll", Device: "Bottich"})
	}
	return d.err
}

func (d *fakeDoor) Leave() error {
	if d.err == nil {
		d.left = true
		d.state = fortress.State{}
	}
	return d.err
}

func (d *fakeDoor) StepOut() error {
	if d.err == nil {
		d.out = true
		d.state.SteppedOut, d.state.Members = true, []fortress.Other{}
	}
	return d.err
}

func (d *fakeDoor) Rejoin() error {
	if d.err == nil {
		d.out = false
		d.state.SteppedOut = false
	}
	return d.err
}

func (d *fakeDoor) Status(_ context.Context, id, lang string) (fortress.MemberStatus, error) {
	d.asked = id + " in " + lang
	if d.err != nil {
		return fortress.MemberStatus{}, d.err
	}
	return fortress.MemberStatus{Report: status.Report{State: status.StateOK}, Log: []status.LogEntry{{ID: "7", Level: status.SeverityWarn, Text: "Plex waits for a backup"}}}, nil
}

func doorCall(a *API, method, path, body string, socket bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if socket {
		r = r.WithContext(onSocket(r.Context()))
	}
	rr := httptest.NewRecorder()
	a.Handler().ServeHTTP(rr, r)
	return rr
}

func TestThePageHearsThatShipLogWasTakenOut(t *testing.T) {
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(&fakeDoor{state: fortress.State{Removed: true}})
	rr := doorCall(a, http.MethodGet, "/api/fortress", "", true)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"removed":true`) || !strings.Contains(rr.Body.String(), `"joined":false`) {
		t.Errorf("state = %d %s", rr.Code, rr.Body)
	}
}

func TestThePhraseJoinsShipLog(t *testing.T) {
	d := &fakeDoor{state: fortress.State{Removed: true}}
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(d)
	rr := doorCall(a, http.MethodPost, "/api/fortress/join", `{"phrase":"legal winner thank year"}`, true)
	if rr.Code != http.StatusOK || d.words != "legal winner thank year" || !strings.Contains(rr.Body.String(), `"joined":true`) {
		t.Errorf("join = %d %s, words %q", rr.Code, rr.Body, d.words)
	}
}

func TestAJoinThatFailsSaysWhyWithACode(t *testing.T) {
	for _, c := range []struct {
		err  error
		code int
		body string
	}{
		{fortress.ErrPhrase, http.StatusBadRequest, `"error":"phrase"`},
		{fortress.ErrMember, http.StatusConflict, `"error":"member"`},
		{fortress.ErrShutOut, http.StatusForbidden, `"error":"closedUntilNewPhrase"`},
	} {
		a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(&fakeDoor{err: c.err})
		rr := doorCall(a, http.MethodPost, "/api/fortress/join", `{"phrase":"x"}`, true)
		if rr.Code != c.code || !strings.Contains(rr.Body.String(), c.body) {
			t.Errorf("%v: %d %s", c.err, rr.Code, rr.Body)
		}
	}
}

func TestTheFortressAnswersOnlyOnTheSocket(t *testing.T) {
	d := &fakeDoor{}
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(d)
	if rr := doorCall(a, http.MethodGet, "/api/fortress", "", false); rr.Code != http.StatusForbidden {
		t.Errorf("state over the network = %d", rr.Code)
	}
	if rr := doorCall(a, http.MethodPost, "/api/fortress/join", `{"phrase":"x"}`, false); rr.Code != http.StatusForbidden || d.words != "" {
		t.Errorf("join over the network = %d, words %q", rr.Code, d.words)
	}
}

func TestThePageRemovesAnotherMember(t *testing.T) {
	d := &fakeDoor{state: fortress.State{Joined: true, Device: "Tower"}}
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(d)
	rr := doorCall(a, http.MethodDelete, "/api/fortress/members/5f3a", "", true)
	if rr.Code != http.StatusOK || d.removed != "5f3a" || !strings.Contains(rr.Body.String(), `"removedMembers":[{"app":"tollroll","name":"TollRoll","device":"Bottich"}]`) {
		t.Errorf("remove = %d %s, removed %q", rr.Code, rr.Body, d.removed)
	}
}

func TestARemovalThatFailsSaysWhyWithACode(t *testing.T) {
	for _, c := range []struct {
		err  error
		code int
		body string
	}{
		{fortress.ErrNoMember, http.StatusNotFound, `"error":"noMember"`},
		{fortress.ErrNotMember, http.StatusConflict, `"error":"noFortress"`},
	} {
		a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(&fakeDoor{err: c.err})
		rr := doorCall(a, http.MethodDelete, "/api/fortress/members/5f3a", "", true)
		if rr.Code != c.code || !strings.Contains(rr.Body.String(), c.body) {
			t.Errorf("%v: %d %s", c.err, rr.Code, rr.Body)
		}
	}
}

func TestOnlyTheSocketRemovesAMember(t *testing.T) {
	d := &fakeDoor{state: fortress.State{Joined: true}}
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(d)
	if rr := doorCall(a, http.MethodDelete, "/api/fortress/members/5f3a", "", false); rr.Code != http.StatusForbidden || d.removed != "" {
		t.Errorf("remove over the network = %d, removed %q", rr.Code, d.removed)
	}
}

func TestThePageTakesShipLogOutOfTheFortress(t *testing.T) {
	d := &fakeDoor{state: fortress.State{Joined: true, Device: "Tower"}}
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(d)
	rr := doorCall(a, http.MethodPost, "/api/fortress/leave", "", true)
	if rr.Code != http.StatusOK || !d.left || !strings.Contains(rr.Body.String(), `"joined":false`) {
		t.Errorf("leave = %d %s", rr.Code, rr.Body)
	}
}

func TestLeavingOutsideAFortressSaysSoWithACode(t *testing.T) {
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(&fakeDoor{err: fortress.ErrNotMember})
	rr := doorCall(a, http.MethodPost, "/api/fortress/leave", "", true)
	if rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), `"error":"notMember"`) {
		t.Errorf("leave = %d %s", rr.Code, rr.Body)
	}
}

func TestThePageReadsAnotherMembersStatusInItsLanguage(t *testing.T) {
	d := &fakeDoor{state: fortress.State{Joined: true}}
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(d)
	rr := doorCall(a, http.MethodGet, "/api/fortress/members/5f3a/status?lang=de", "", true)
	body := rr.Body.String()
	if rr.Code != http.StatusOK || d.asked != "5f3a in de" || !strings.Contains(body, `"report":{`) || !strings.Contains(body, `"log":[{"id":"7"`) {
		t.Errorf("status = %d %s, asked %q", rr.Code, body, d.asked)
	}
}

func TestAStatusThatFailsSaysWhyWithACode(t *testing.T) {
	for _, c := range []struct {
		err  error
		code int
		body string
	}{
		{fortress.ErrNoMember, http.StatusNotFound, `"error":"noMember"`},
		{fortress.ErrNotMember, http.StatusConflict, `"error":"noFortress"`},
		{errors.New("member 5f3a is not reachable"), http.StatusBadGateway, `"error":"unreachable"`},
	} {
		a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(&fakeDoor{err: c.err})
		rr := doorCall(a, http.MethodGet, "/api/fortress/members/5f3a/status", "", true)
		if rr.Code != c.code || !strings.Contains(rr.Body.String(), c.body) {
			t.Errorf("%v: %d %s", c.err, rr.Code, rr.Body)
		}
	}
}

func TestOnlyTheSocketLeavesOrReadsAMember(t *testing.T) {
	d := &fakeDoor{state: fortress.State{Joined: true}}
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(d)
	if rr := doorCall(a, http.MethodPost, "/api/fortress/leave", "", false); rr.Code != http.StatusForbidden || d.left {
		t.Errorf("leave over the network = %d, left %v", rr.Code, d.left)
	}
	if rr := doorCall(a, http.MethodGet, "/api/fortress/members/5f3a/status", "", false); rr.Code != http.StatusForbidden || d.asked != "" {
		t.Errorf("status over the network = %d, asked %q", rr.Code, d.asked)
	}
}

func TestThePageStepsShipLogOutAndBackIn(t *testing.T) {
	d := &fakeDoor{state: fortress.State{Joined: true, Device: "Tower"}}
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(d)
	rr := doorCall(a, http.MethodPost, "/api/fortress/out", "", true)
	if rr.Code != http.StatusOK || !d.out || !strings.Contains(rr.Body.String(), `"steppedOut":true`) {
		t.Errorf("out = %d %s", rr.Code, rr.Body)
	}
	rr = doorCall(a, http.MethodPost, "/api/fortress/rejoin", "", true)
	if rr.Code != http.StatusOK || d.out || !strings.Contains(rr.Body.String(), `"steppedOut":false`) {
		t.Errorf("rejoin = %d %s", rr.Code, rr.Body)
	}
}

func TestSteppingOutOrBackOutsideAFortressSaysSoWithACode(t *testing.T) {
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(&fakeDoor{err: fortress.ErrNotMember})
	for _, path := range []string{"/api/fortress/out", "/api/fortress/rejoin"} {
		rr := doorCall(a, http.MethodPost, path, "", true)
		if rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), `"error":"notMember"`) {
			t.Errorf("%s = %d %s", path, rr.Code, rr.Body)
		}
	}
}

func TestOnlyTheSocketStepsShipLogOutOrBackIn(t *testing.T) {
	d := &fakeDoor{state: fortress.State{Joined: true, SteppedOut: true}}
	a := New(fakeSource{}, &fakeOverrides{}, &fakeRefresher{}, "").WithDoor(d)
	d.out = true
	if rr := doorCall(a, http.MethodPost, "/api/fortress/rejoin", "", false); rr.Code != http.StatusForbidden || !d.out {
		t.Errorf("rejoin over the network = %d, out %v", rr.Code, d.out)
	}
	d.out = false
	if rr := doorCall(a, http.MethodPost, "/api/fortress/out", "", false); rr.Code != http.StatusForbidden || d.out {
		t.Errorf("out over the network = %d, out %v", rr.Code, d.out)
	}
}
