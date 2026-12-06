package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"gin-test/internal/app"
)

// 本文件是 HTTP 接口层的单元测试。
//
// 测试不启动真实服务器，而是用 net/http/httptest 构造请求并直接交给
// Gin 引擎处理。这样可以精确断言状态码和响应体，而且执行速度很快。

// newTestRouter 为每个测试创建一套全新的路由和存储。
//
// 关键点：
//   - gin.SetMode(gin.TestMode) 关闭调试输出；
//   - 不传入 gin.Logger()，避免测试输出被访问日志刷屏；
//   - 每次调用都新建 UserStore，保证用例之间数据隔离。
func newTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	return app.NewRouter(app.NewMemoryUserStore())
}

// doRequest 构造并发送一次 HTTP 请求，返回响应记录器。
//
// 参数：
//   - r：实现了 http.Handler 的路由（这里是 *gin.Engine）；
//   - method：HTTP 方法；
//   - path：请求路径；
//   - body：请求体，nil 表示无请求体；非 nil 时会被序列化为 JSON，
//     并自动设置 Content-Type: application/json。
//
// 返回值 *httptest.ResponseRecorder 包含状态码、响应头和响应体，
// 供测试断言使用。
func doRequest(t *testing.T, r http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper() // 失败时报告调用方的行号，而不是本辅助函数内部的行号

	// 统一用 bytes.Reader 承载请求体：nil 时也使用空的 Reader，
	// 避免 httptest.NewRequest 收到 nil 后行为不一致。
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

	// httptest.NewRequest 构造 *http.Request，但不会真正发起网络连接。
	req := httptest.NewRequest(method, path, reader)
	if hasBody {
		req.Header.Set("Content-Type", "application/json")
	}

	// ResponseRecorder 实现了 http.ResponseWriter，用来捕获处理器写入的响应。
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// decodeJSON 把响应体反序列化为任意类型 T。
//
// 泛型让调用方可以写成 decodeJSON[User](t, w) 或
// decodeJSON[[]User](t, w)，避免重复的类型断言代码。
// 反序列化失败时立即终止测试，并打印原始响应体方便排查。
func decodeJSON[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()

	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode response %q: %v", w.Body.String(), err)
	}
	return v
}

// TestHealthCheck 验证根路径健康检查接口返回 200 和预期提示信息。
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

// TestUserCRUDFlow 按顺序走完完整的 CRUD 生命周期：
//
//	创建 → 查询详情 → 查询列表 → 更新 → 删除 → 删除后再查询
//
// 这是一个端到端的主流程测试，覆盖了路由、参数解析、校验、
// 存储和响应序列化的完整链路。
func TestUserCRUDFlow(t *testing.T) {
	r := newTestRouter()

	// ---------- 创建：期望 201 Created，返回自动分配的 ID ----------
	w := doRequest(t, r, http.MethodPost, "/api/users", gin.H{
		"name":  "Alice",
		"email": "alice@example.com",
		"age":   30,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d, body = %s", w.Code, http.StatusCreated, w.Body.String())
	}
	created := decodeJSON[app.User](t, w)
	if created.ID != 1 || created.Name != "Alice" || created.Email != "alice@example.com" || created.Age != 30 {
		t.Fatalf("created user = %+v", created)
	}

	// ---------- 查询详情：期望 200，数据与创建返回一致 ----------
	w = doRequest(t, r, http.MethodGet, "/api/users/1", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get status = %d, want %d", w.Code, http.StatusOK)
	}
	if got := decodeJSON[app.User](t, w); got != created {
		t.Errorf("get user = %+v, want %+v", got, created)
	}

	// ---------- 查询列表：期望 200，且只包含刚创建的用户 ----------
	w = doRequest(t, r, http.MethodGet, "/api/users", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d", w.Code, http.StatusOK)
	}
	if users := decodeJSON[[]app.User](t, w); len(users) != 1 || users[0] != created {
		t.Errorf("list users = %+v, want [%+v]", users, created)
	}

	// ---------- 更新：期望 200，返回更新后的完整用户 ----------
	w = doRequest(t, r, http.MethodPut, "/api/users/1", gin.H{
		"name":  "Alice Smith",
		"email": "alice.smith@example.com",
		"age":   31,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
	updated := decodeJSON[app.User](t, w)
	if updated.ID != 1 || updated.Name != "Alice Smith" || updated.Age != 31 {
		t.Errorf("updated user = %+v", updated)
	}

	// ---------- 删除：期望 204 No Content，且响应体为空 ----------
	w = doRequest(t, r, http.MethodDelete, "/api/users/1", nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d", w.Code, http.StatusNoContent)
	}
	if w.Body.Len() != 0 {
		t.Errorf("delete body = %q, want empty", w.Body.String())
	}

	// ---------- 删除后查询：期望 404，确认数据确实被移除 ----------
	w = doRequest(t, r, http.MethodGet, "/api/users/1", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("get after delete status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

// TestListEmptyReturnsJSONArray 验证空列表的 JSON 表示是 [] 而不是 null。
//
// 这是前端非常容易踩坑的细节：null 需要额外判空，
// 而 [] 可以直接遍历。存储层的 List 通过 make 保证了这一点。
func TestListEmptyReturnsJSONArray(t *testing.T) {
	w := doRequest(t, newTestRouter(), http.MethodGet, "/api/users", nil)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if body := strings.TrimSpace(w.Body.String()); body != "[]" {
		t.Errorf("body = %q, want %q", body, "[]")
	}
}

// TestCreateUserValidation 用表驱动方式覆盖创建接口的校验失败分支。
//
// 每个用例都应返回 400，且响应体中包含非空的 error 字段。
// 表驱动的好处是新增规则时只需增加一行数据，不用复制测试逻辑。
func TestCreateUserValidation(t *testing.T) {
	tests := []struct {
		name string
		body any
	}{
		{name: "缺少用户名", body: gin.H{"email": "alice@example.com", "age": 30}},
		{name: "邮箱格式非法", body: gin.H{"name": "Alice", "email": "not-an-email", "age": 30}},
		{name: "年龄为负数", body: gin.H{"name": "Alice", "email": "alice@example.com", "age": -1}},
		{name: "年龄超过上限", body: gin.H{"name": "Alice", "email": "alice@example.com", "age": 151}},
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

// TestCreateUserMalformedJSON 验证请求体不是合法 JSON 时返回 400。
//
// 这里直接构造原始字符串请求，绕过 doRequest 的 JSON 序列化，
// 因为目的就是发送一段"坏 JSON"（缺少右括号）。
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

// TestUserNotFound 验证 get / update / delete 三种操作
// 在用户不存在时都返回 404。
func TestUserNotFound(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{name: "查询", method: http.MethodGet, path: "/api/users/99"},
		{name: "更新", method: http.MethodPut, path: "/api/users/99", body: gin.H{
			"name": "Ghost", "email": "ghost@example.com", "age": 1,
		}},
		{name: "删除", method: http.MethodDelete, path: "/api/users/99"},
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

// TestInvalidUserID 验证非法路径参数统一返回 400。
//
// 覆盖的情况包括：非数字、0、负数。
// 注意：更新请求同时带上合法请求体，确保 400 是由 ID 引起的，
// 而不是被请求体校验"抢先"触发。
func TestInvalidUserID(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{name: "查询非数字 ID", method: http.MethodGet, path: "/api/users/abc"},
		{name: "查询 ID 为 0", method: http.MethodGet, path: "/api/users/0"},
		{name: "查询负数 ID", method: http.MethodGet, path: "/api/users/-1"},
		{name: "更新非数字 ID", method: http.MethodPut, path: "/api/users/abc", body: gin.H{
			"name": "Alice", "email": "alice@example.com", "age": 30,
		}},
		{name: "删除非数字 ID", method: http.MethodDelete, path: "/api/users/abc"},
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
