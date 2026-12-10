package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// aasaServer serves the routes of a server that has never touched Postgres.
// Handler only registers routes, so the public ones can be exercised without
// a database.
func aasaServer(t *testing.T, appID string) *httptest.Server {
	t.Helper()
	hs := httptest.NewServer((&Server{cfg: Config{AppleAppID: appID}}).Handler())
	t.Cleanup(hs.Close)
	return hs
}

func getAASA(t *testing.T, hs *httptest.Server, method string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, hs.URL+"/.well-known/apple-app-site-association", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := hs.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(body)
}

func TestAppleAppSiteAssociation_ServesTheAppID(t *testing.T) {
	const appID = "TEAMID1234.party.j13g.tt"
	resp, body := getAASA(t, aasaServer(t, appID), http.MethodGet)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var doc struct {
		Applinks struct {
			Details []struct {
				AppIDs     []string         `json:"appIDs"`
				Components []map[string]any `json:"components"`
			} `json:"details"`
		} `json:"applinks"`
	}
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("body is not JSON: %v (%q)", err, body)
	}
	if len(doc.Applinks.Details) != 1 {
		t.Fatalf("applinks.details = %v, want exactly one entry", doc.Applinks.Details)
	}
	d := doc.Applinks.Details[0]
	if len(d.AppIDs) != 1 || d.AppIDs[0] != appID {
		t.Errorf("appIDs = %v, want [%s]", d.AppIDs, appID)
	}
	// The components have to describe the links the web UI writes and the app
	// parses: root path, both query parameters present.
	if len(d.Components) != 1 {
		t.Fatalf("components = %v, want exactly one entry", d.Components)
	}
	if got := d.Components[0]["/"]; got != "/" {
		t.Errorf(`components[0]["/"] = %v, want "/"`, got)
	}
	query, ok := d.Components[0]["?"].(map[string]any)
	if !ok {
		t.Fatalf(`components[0]["?"] = %#v, want an object`, d.Components[0]["?"])
	}
	if len(query) != 2 || query["project"] != "*" || query["task"] != "*" {
		t.Errorf(`components[0]["?"] = %v, want {"project":"*","task":"*"}`, query)
	}
}

func TestAppleAppSiteAssociation_UnsetIsNotFound(t *testing.T) {
	resp, body := getAASA(t, aasaServer(t, ""), http.MethodGet)

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", resp.StatusCode, body)
	}
	// An association file claiming no app would be worse than a 404.
	if strings.Contains(body, "applinks") {
		t.Errorf("unset app id still served an association file: %q", body)
	}
}

func TestAppleAppSiteAssociation_IsPublicAndUnredirected(t *testing.T) {
	hs := aasaServer(t, "TEAMID1234.party.j13g.tt")

	// No Authorization header, and the client must not be redirected: Apple's
	// CDN fetches the file with no credentials.
	req, err := http.NewRequest(http.MethodGet, hs.URL+"/.well-known/apple-app-site-association", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := hs.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200 without credentials", resp.StatusCode)
	}
	if resp.Request.URL.Path != "/.well-known/apple-app-site-association" {
		t.Errorf("followed a redirect to %s", resp.Request.URL)
	}

	// The API is still behind authentication; the route did not open it.
	api, err := hs.Client().Get(hs.URL + "/api/v1/whoami")
	if err != nil {
		t.Fatal(err)
	}
	defer api.Body.Close()
	if api.StatusCode != http.StatusUnauthorized {
		t.Errorf("/api/v1/whoami status = %d, want 401", api.StatusCode)
	}
}

func TestAppleAppSiteAssociation_HeadIsAnswered(t *testing.T) {
	resp, _ := getAASA(t, aasaServer(t, "TEAMID1234.party.j13g.tt"), http.MethodHead)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("HEAD status = %d, want 200", resp.StatusCode)
	}
}
