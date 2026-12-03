package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRejectRebinding(t *testing.T) {
	cases := []struct {
		name   string
		host   string
		header string
		want   int
	}{
		{"MCP client on any host", "mcp.internal:3000", "", http.StatusOK},
		{"browser on 127.0.0.1", "127.0.0.1:3000", "Origin", http.StatusOK},
		{"browser on localhost", "localhost:3000", "Sec-Fetch-Site", http.StatusOK},
		{"browser on [::1]", "[::1]:3000", "Origin", http.StatusOK},
		{"browser on a rebound name", "attacker.example:3000", "Origin", http.StatusForbidden},
		{"browser on a rebound name without Origin", "attacker.example:3000", "Sec-Fetch-Site", http.StatusForbidden},
	}
	ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", nil)
			r.Host = tc.host
			if tc.header != "" {
				r.Header.Set(tc.header, "same-origin")
			}
			w := httptest.NewRecorder()
			rejectRebinding(ok).ServeHTTP(w, r)
			assert.Equal(t, tc.want, w.Code)
		})
	}
}
