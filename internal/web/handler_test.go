package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tkmbr/mahjong-score/internal/domain"
	"github.com/tkmbr/mahjong-score/internal/repository/sqlite"
)

func TestSessionWriteProtection(t *testing.T) {
	repository, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()
	handler := NewHandler(repository)
	const body = `{"name":"卓","playedAt":"2026-12-02"}`
	tests := []struct {
		name        string
		origin      string
		contentType string
		body        string
		want        int
	}{
		{"cross-origin", "https://other.example", "application/json", body, http.StatusForbidden},
		{"wrong content type", "https://mahjong.example", "text/plain", body, http.StatusBadRequest},
		{"trailing JSON", "https://mahjong.example", "application/json", body + "{}", http.StatusBadRequest},
		{"same-origin", "https://mahjong.example", "application/json; charset=UTF-8", body, http.StatusCreated},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "https://mahjong.example/api/sessions", strings.NewReader(test.body))
			request.Header.Set("Origin", test.origin)
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.want, response.Body)
			}
		})
	}
}

func TestSharedTableAPI(t *testing.T) {
	repository, err := sqlite.Open(filepath.Join(t.TempDir(), "table.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()
	handler := NewHandler(repository)
	call := func(method, path, body string, headers map[string]string, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, want, response.Body.String())
		}
		return response.Body.Bytes()
	}
	call("POST", "/api/sessions", `{"name":"試験卓","playedAt":"2026-12-11"}`, nil, 201)
	const payload = `{"results":[{"playerId":"one","playerName":"同名","score":1},{"playerId":"two","playerName":"同名","score":2},{"playerId":"three","playerName":"別名","score":-3}]}`
	url := "/api/sessions/1/games"
	key := map[string]string{"Idempotency-Key": "test"}
	created := call("POST", url, payload, key, 201)
	replay := call("POST", url, payload, key, 201)
	if !bytes.Equal(created, replay) {
		t.Fatalf("creation replay differs: %s / %s", created, replay)
	}
	first := map[string]string{"X-Record-Version": "1"}
	call("DELETE", "/api/sessions/1", "", first, 409)
	call("PUT", url+"/1", payload, nil, 428)
	updated := call("PUT", url+"/1", payload, first, 200)
	var g domain.Game
	if err := json.Unmarshal(updated, &g); err != nil || g.Version != 2 || g.CreatedAt.IsZero() {
		t.Fatalf("updated = %s", updated)
	}
	call("PUT", url+"/1", payload, first, 409)
	call("DELETE", url+"/1", "", first, 409)
	dump := call("GET", "/api/export", "", nil, 200)
	call("POST", "/api/import", string(dump), nil, 201)
	result := call("GET", "/api/sessions/2/games", "", nil, 200)
	var games []domain.Game
	if err := json.Unmarshal(result, &games); err != nil || len(games) != 1 || !reflect.DeepEqual(games[0].Results, g.Results) {
		t.Fatalf("restored = %s", result)
	}
	call("DELETE", url+"/1", "", map[string]string{"X-Record-Version": "2"}, 204)
	call("POST", url, payload, key, 201)
	if got := strings.TrimSpace(string(call("GET", url, "", nil, 200))); got != "[]" {
		t.Fatalf("a replay resurrected deleted game: %s", got)
	}
}
