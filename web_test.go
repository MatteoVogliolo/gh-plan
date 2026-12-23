package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testWebServer(t *testing.T) *webServer {
	plan := testPlan(t)
	return newWebServer(Project{Owner: "octo", Number: 1, Title: "Octo plan", URL: "https://github.com/orgs/octo/projects/1"}, "token", func(all bool) (View, error) {
		return plan.View("octo", all), nil
	})
}

func get(t *testing.T, h http.Handler, path string) (int, string) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	body, _ := io.ReadAll(rec.Body)
	return rec.Code, string(body)
}

func TestWebServerServesThePageUnderItsToken(t *testing.T) {
	s := testWebServer(t)
	code, body := get(t, s, "/token/")
	if code != http.StatusOK {
		t.Fatalf("the page answers %d:\n%s", code, body)
	}
	for _, want := range []string{
		`<title>Octo plan</title>`,
		`<a href="https://github.com/orgs/octo/projects/1" target="_blank" title="Open the project on GitHub">octo/1</a>`,
		`src="` + mermaidScript + `" integrity="` + mermaidIntegrity + `"`,
		`click octo_app_2 href \"u2\" _blank`,
		`click later href \"?all\" _self`,
		`<a href="?" aria-current="page">Now and next</a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %q:\n%s", want, body)
		}
	}
	if _, body := get(t, s, "/token/?all"); !strings.Contains(body, `<a href="?all" aria-current="page">Every issue</a>`) || strings.Contains(body, "click later") {
		t.Errorf("the page of every issue is wrong:\n%s", body)
	}
	for _, path := range []string{"/", "/other/", "/token"} {
		if code, _ := get(t, s, path); code != http.StatusNotFound {
			t.Errorf("%s answers %d, not 404", path, code)
		}
	}
}

func TestWebServerStopsOnceNoPageIsOpen(t *testing.T) {
	s := testWebServer(t)
	s.grace = 20 * time.Millisecond
	s.enter()
	s.leave()
	s.enter()
	time.Sleep(3 * s.grace)
	select {
	case <-s.done:
		t.Fatal("the server stopped while a page was open")
	default:
	}
	s.leave()
	select {
	case <-s.done:
	case <-time.After(time.Second):
		t.Fatal("the server kept running after the page closed")
	}
}
