package openaiapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func guardOK() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

func TestRequestGuardRejectsForeignHostForLoopbackBind(t *testing.T) {
	h := RequestGuardMiddleware("127.0.0.1:7872", CORSConfig{}, guardOK())
	req := httptest.NewRequest(http.MethodGet, "http://evil.example/api/sessions", nil)
	req.Host = "evil.example"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign Host status = %d, want 403", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "http://localhost:7872/api/sessions", nil)
	req.Host = "localhost:7872"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("loopback Host status = %d, want 200", rec.Code)
	}
}

func TestRequestGuardRejectsCrossOriginAndNonJSONStateChange(t *testing.T) {
	h := RequestGuardMiddleware("127.0.0.1:7872", CORSConfig{}, guardOK())

	makeReq := func(origin, contentType string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7872/v1/chat/completions", strings.NewReader(`{"messages":[]}`))
		req.Host = "127.0.0.1:7872"
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		return req
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq("https://evil.example", "text/plain"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign Origin status = %d, want 403", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq("", "text/plain"))
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("non-JSON Content-Type status = %d, want 415", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq("http://127.0.0.1:7872", "application/json; charset=utf-8"))
	if rec.Code != http.StatusOK {
		t.Fatalf("same-origin JSON status = %d, want 200", rec.Code)
	}
}

func TestRequestGuardRejectsCrossOriginWebSocketHandshake(t *testing.T) {
	h := RequestGuardMiddleware("127.0.0.1:7872", CORSConfig{}, guardOK())
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7872/ws/runs", nil)
	req.Host = "127.0.0.1:7872"
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign websocket Origin status = %d, want 403", rec.Code)
	}
}
