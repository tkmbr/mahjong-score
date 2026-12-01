package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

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
