package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jirugenpeak/bifrost/internal/handoff"
	"github.com/jirugenpeak/bifrost/internal/platform"
)

func TestArrangementRouteSavesOnlyValidLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layout.json")
	handler := arrangementHandler("/preview/", arrangementSession{Path: path},
		[]platform.Monitor{{ID: "123", Primary: true}})
	valid := `{"display":"123","side":"right","local":{"start":0,"end":10000},"remote":{"start":1000,"end":9000}}`
	post := func(url, body string) int {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, url, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}

	if status := post("/layout", valid); status != http.StatusNotFound {
		t.Fatalf("request without the preview path returned %d", status)
	}
	if status := post("/preview/layout", strings.Replace(valid, "123", "unknown", 1)); status != http.StatusBadRequest {
		t.Fatalf("request with unavailable monitor returned %d", status)
	}
	if status := post("/preview/layout", strings.Replace(valid, "9000", "10001", 1)); status != http.StatusBadRequest {
		t.Fatalf("request with invalid edge range returned %d", status)
	}
	if status := post("/preview/layout", valid); status != http.StatusNoContent {
		t.Fatalf("save returned %d", status)
	}
	layout, err := readArrangement(path)
	if err != nil || layout.Display != "123" || layout.Side != handoff.Right || layout.Remote.Start != 1000 {
		t.Fatalf("saved layout = %+v, %v", layout, err)
	}
}
