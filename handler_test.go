package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	return NewRouter(NewUserStore())
}

// doRequest 发送 JSON 请求并返回响应记录器。
func doRequest(t *testing.T, r http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()

	var reader *bytes.Reader
	hasBody := body != nil
	if hasBody {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}

	req := httptest.NewRequest(method, path, reader)
	if hasBody {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decodeJSON[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()

	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode response %q: %v", w.Body.String(), err)
	}
	return v
}

func TestHealthCheck(t *testing.T) {
	w := doRequest(t, newTestRouter(), http.MethodGet, "/", nil)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	got := decodeJSON[map[string]string](t, w)
	if got["message"] != "gin-test is running" {
		t.Errorf("message = %q, want %q", got["message"], "gin-test is running")
	}
}

func TestUserCRUDFlow(t *testing.T) {
	r := newTestRouter()

	// Create
	w := doRequest(t, r, http.MethodPost, "/api/users", gin.H{
		"name":  "Alice",
		"email": "alice@example.com",
		"age":   30,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d, body = %s", w.Code, http.StatusCreated, w.Body.String())
	}
	created := decodeJSON[User](t, w)
	if created.ID != 1 || created.Name != "Alice" || created.Email != "alice@example.com" || created.Age != 30 {
		t.Fatalf("created user = %+v", created)
	}

	// Get
	w = doRequest(t, r, http.MethodGet, "/api/users/1", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get status = %d, want %d", w.Code, http.StatusOK)
	}
	if got := decodeJSON[User](t, w); got != created {
		t.Errorf("get user = %+v, want %+v", got, created)
	}

	// List
	w = doRequest(t, r, http.MethodGet, "/api/users", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d", w.Code, http.StatusOK)
	}
	if users := decodeJSON[[]User](t, w); len(users) != 1 || users[0] != created {
		t.Errorf("list users = %+v, want [%+v]", users, created)
	}

	// Update
	w = doRequest(t, r, http.MethodPut, "/api/users/1", gin.H{
		"name":  "Alice Smith",
		"email": "alice.smith@example.com",
		"age":   31,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
	updated := decodeJSON[User](t, w)
	if updated.ID != 1 || updated.Name != "Alice Smith" || updated.Age != 31 {
		t.Errorf("updated user = %+v", updated)
	}

	// Delete
	w = doRequest(t, r, http.MethodDelete, "/api/users/1", nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d", w.Code, http.StatusNoContent)
	}
	if w.Body.Len() != 0 {
		t.Errorf("delete body = %q, want empty", w.Body.String())
	}

	// Get after delete
	w = doRequest(t, r, http.MethodGet, "/api/users/1", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("get after delete status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestListEmptyReturnsJSONArray(t *testing.T) {
	w := doRequest(t, newTestRouter(), http.MethodGet, "/api/users", nil)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if body := strings.TrimSpace(w.Body.String()); body != "[]" {
		t.Errorf("body = %q, want %q", body, "[]")
	}
}

func TestCreateUserValidation(t *testing.T) {
	tests := []struct {
		name string
		body any
	}{
		{name: "missing name", body: gin.H{"email": "alice@example.com", "age": 30}},
		{name: "invalid email", body: gin.H{"name": "Alice", "email": "not-an-email", "age": 30}},
		{name: "negative age", body: gin.H{"name": "Alice", "email": "alice@example.com", "age": -1}},
		{name: "age too large", body: gin.H{"name": "Alice", "email": "alice@example.com", "age": 151}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, newTestRouter(), http.MethodPost, "/api/users", tt.body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d, body = %s", w.Code, http.StatusBadRequest, w.Body.String())
			}
			if got := decodeJSON[map[string]string](t, w); got["error"] == "" {
				t.Errorf("expected error message, got %s", w.Body.String())
			}
		})
	}
}

func TestCreateUserMalformedJSON(t *testing.T) {
	r := newTestRouter()

	req := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{"name":`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestUserNotFound(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{name: "get", method: http.MethodGet, path: "/api/users/99"},
		{name: "update", method: http.MethodPut, path: "/api/users/99", body: gin.H{
			"name": "Ghost", "email": "ghost@example.com", "age": 1,
		}},
		{name: "delete", method: http.MethodDelete, path: "/api/users/99"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, newTestRouter(), tt.method, tt.path, tt.body)
			if w.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusNotFound)
			}
		})
	}
}

func TestInvalidUserID(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{name: "get non-numeric", method: http.MethodGet, path: "/api/users/abc"},
		{name: "get zero", method: http.MethodGet, path: "/api/users/0"},
		{name: "get negative", method: http.MethodGet, path: "/api/users/-1"},
		{name: "update non-numeric", method: http.MethodPut, path: "/api/users/abc", body: gin.H{
			"name": "Alice", "email": "alice@example.com", "age": 30,
		}},
		{name: "delete non-numeric", method: http.MethodDelete, path: "/api/users/abc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, newTestRouter(), tt.method, tt.path, tt.body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
			}
		})
	}
}
