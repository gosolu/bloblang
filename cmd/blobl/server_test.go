package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosolu/bloblang/internal/testutil/assert"
	"github.com/gosolu/bloblang/internal/testutil/require"
)

func TestServerSecurityAndExecute(t *testing.T) {
	cfg := serverConfig{host: "localhost", port: "4195"}
	fSync := newFileSync("", "", false)
	defer fSync.close()
	handler := newServerHandler(cfg, fSync)

	validBody := `{"mapping":"root.out = this.msg.uppercase()","input":"{\"msg\":\"hi\"}"}`

	t.Run("valid execute request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:4195/execute", strings.NewReader(validBody))
		req.Host = "localhost:4195"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:4195")

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var resp struct {
			ParseError   string `json:"parse_error"`
			MappingError string `json:"mapping_error"`
			Result       string `json:"result"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Empty(t, resp.ParseError)
		assert.Empty(t, resp.MappingError)
		assert.JSONEq(t, `{"out":"HI"}`, resp.Result)
	})

	t.Run("rejects DNS rebinding Host on execute and index", func(t *testing.T) {
		for _, path := range []string{"/", "/execute"} {
			req := httptest.NewRequest(http.MethodPost, "http://evil.com:4195"+path, strings.NewReader(validBody))
			req.Host = "evil.com:4195"
			req.Header.Set("Content-Type", "application/json")

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusForbidden, rec.Code, path)
		}
	})

	t.Run("rejects cross-site Origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:4195/execute", strings.NewReader(validBody))
		req.Host = "localhost:4195"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://evil.example")

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("rejects non-JSON Content-Type (simple CORS POST)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:4195/execute", strings.NewReader(validBody))
		req.Host = "localhost:4195"
		req.Header.Set("Content-Type", "text/plain")

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnsupportedMediaType, rec.Code)
	})

	t.Run("rejects GET on execute", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://localhost:4195/execute", nil)
		req.Host = "localhost:4195"

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	})

	t.Run("rejects oversized body", func(t *testing.T) {
		var huge bytes.Buffer
		huge.WriteString(`{"mapping":"`)
		huge.Write(bytes.Repeat([]byte("a"), maxExecuteBodyBytes+1024))
		huge.WriteString(`","input":"{}"}`)
		req := httptest.NewRequest(http.MethodPost, "http://localhost:4195/execute", &huge)
		req.Host = "localhost:4195"
		req.Header.Set("Content-Type", "application/json")

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	})

	t.Run("allows 127.0.0.1 and IPv6 loopback", func(t *testing.T) {
		for _, host := range []string{"127.0.0.1:4195", "[::1]:4195", "localhost"} {
			req := httptest.NewRequest(http.MethodGet, "http://"+host+"/", nil)
			req.Host = host
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code, host)
		}
	})
}

func TestFileSyncCloseFlushesAndStops(t *testing.T) {
	dir := t.TempDir()
	inFile := filepath.Join(dir, "in.json")
	mapFile := filepath.Join(dir, "map.blobl")

	fSync := newFileSync(inFile, mapFile, true)
	fSync.update(`{"a":1}`, "root = this")
	fSync.close()
	// Calling close twice must be safe (idempotent).
	fSync.close()

	gotIn, err := os.ReadFile(inFile)
	require.NoError(t, err)
	assert.Equal(t, `{"a":1}`, string(gotIn))

	gotMap, err := os.ReadFile(mapFile)
	require.NoError(t, err)
	assert.Equal(t, "root = this", string(gotMap))
}
