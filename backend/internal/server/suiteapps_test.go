// @file suiteapps_test.go
// @description Tests the suite apps list: parsing of REEL_SUITE_APPS, the empty answer when unset, and 401 when signed out.
// Used by: go test.
package server_test

import (
	"net/http"
	"reflect"
	"testing"

	"reel/internal/server"
	"reel/internal/testutil"
)

func TestParseSuiteApps(t *testing.T) {
	got := server.ParseSuiteApps(" Yard=https://yard.home , Drift=http://drift.lan:3000,bad,=https://x.y,Files=ftp://h,Reel=,Other=not a url")
	want := []server.SuiteApp{
		{ID: "yard", Name: "Yard", URL: "https://yard.home"},
		{ID: "drift", Name: "Drift", URL: "http://drift.lan:3000"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if got := server.ParseSuiteApps(""); got == nil || len(got) != 0 {
		t.Fatalf("empty must be an empty list, got %#v", got)
	}
}

func TestSuiteAppsAnswersSignedInPeople(t *testing.T) {
	s := newServer(t, map[string]string{"REEL_SUITE_APPS": "Yard=https://yard.home"})
	user := testutil.CreateUser(t, s.App, "u@example.com", goodPassword)
	rec := s.Get("/api/suite/apps", bearer(testutil.Token(t, user)))
	if rec.Code != http.StatusOK || !contains(rec.Body.String(), `"apps":[{"id":"yard","name":"Yard","url":"https://yard.home"}]`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestSuiteAppsIsEmptyWhenUnsetAndNeedsASignIn(t *testing.T) {
	s := newServer(t, map[string]string{})
	user := testutil.CreateUser(t, s.App, "u@example.com", goodPassword)
	rec := s.Get("/api/suite/apps", bearer(testutil.Token(t, user)))
	if rec.Code != http.StatusOK || !contains(rec.Body.String(), `{"apps":[]}`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := s.Get("/api/suite/apps", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", rec.Code)
	}
}
