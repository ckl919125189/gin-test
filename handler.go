package main

import (
	"errors"
	"log"
	"net/http" // 提供 HTTP 状态码常量，如 StatusCreated
	"strconv"  // 把路径参数中的字符串 ID 解析为 int64

	"github.com/gin-gonic/gin"
)

// 本文件实现用户相关的 HTTP 处理器。
//
// 处理器只负责三件事：
//  1. 解析并校验 HTTP 请求（路径参数、请求体）；
//  2. 调用存储层完成业务操作；
//  3. 把结果转换为 JSON 响应和合适的 HTTP 状态码。
//
// 业务规则（如 ID 分配、数据一致性）全部下沉到 store.go，
// 这样存储层可以脱离 HTTP 单独测试。

// userRequest 是创建和更新用户的 HTTP 请求体。
//
// 它与存储模型 User 分开定义，原因有二：
//  1. 客户端不应指定 ID，ID 只能由存储层分配；
//  2. binding tag 用于声明校验规则，由 Gin 内置的 validator 自动执行：
//     - required：字段必须存在且不能是零值（空字符串、0 等）；
//     - email：值必须符合邮箱格式；
//     - gte=0,lte=150：数值必须在 [0, 150] 区间内。
//
// 校验失败时 ShouldBindJSON 会返回 error，处理器据此返回 400。
type userRequest struct {
	Name  string `json:"name" binding:"required"`        // 用户名：必填
	Email string `json:"email" binding:"required,email"` // 邮箱：必填且格式合法
	Age   int    `json:"age" binding:"gte=0,lte=150"`    // 年龄：0–150（可省略，默认 0）
}

// toUser 把请求体转换为存储模型。
//
// 注意这里不会设置 ID：ID 由 UserStore.Create 统一分配，
// 从源头上避免客户端通过请求体伪造 ID。
func (r userRequest) toUser() User {
	return User{Name: r.Name, Email: r.Email, Age: r.Age}
}

// UserHandler 聚合用户相关的 HTTP 处理器。
//
// 存储实例通过字段注入而不是使用全局变量：
// 每个测试都可以创建独立的 UserStore，用例之间互不影响。
type UserHandler struct {
	store UserStore
}

// NewUserHandler 创建一个绑定到指定存储的处理器。
func NewUserHandler(store UserStore) *UserHandler {
	return &UserHandler{store: store}
}

// Register 把所有用户相关路由注册到给定的路由组上。
//
// 路由表：
//
//	GET    /users      查询用户列表
//	GET    /users/:id  查询单个用户
//	POST   /users      创建用户
//	PUT    /users/:id  更新用户
//	DELETE /users/:id  删除用户
//
// 调用方通常传入 r.Group("/api")，最终对外路径形如 /api/users。
// 使用路由组的好处是：未来统一加前缀或中间件时只需改一处。
func (h *UserHandler) Register(rg *gin.RouterGroup) {
	rg.GET("/users", h.list)
	rg.GET("/users/:id", h.get)
	rg.POST("/users", h.create)
	rg.PUT("/users/:id", h.update)
	rg.DELETE("/users/:id", h.delete)
}

// list 处理 GET /users，返回全部用户。
//
// 读取操作无副作用，任何情况下都返回 200；
// 没有用户时返回空数组 []（由存储层保证），而不是 null。
// c.JSON 会自动设置 Content-Type: application/json 并序列化响应体。
func (h *UserHandler) list(c *gin.Context) {
	users, err := h.store.List(c.Request.Context())
	if err != nil {
		writeStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, users)
}

// get 处理 GET /users/:id，返回单个用户。
//
// 状态码约定：
//   - 200：查询成功；
//   - 400：路径参数不是合法的正整数；
//   - 404：用户不存在。
func (h *UserHandler) get(c *gin.Context) {
	// 先解析并校验路径参数；失败时 parseID 已自行写入 400 响应，
	// 这里只需直接返回，避免重复写响应头。
	id, ok := parseID(c)
	if !ok {
		return
	}
	// 存储层返回 ErrNotFound 时统一映射为 404。
	// 错误信息放在 {"error": "..."} 中，方便客户端解析。
	u, err := h.store.Get(c.Request.Context(), id)
	if err != nil {
		writeStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

// create 处理 POST /users，创建用户。
//
// ShouldBindJSON 会完成两步：
//  1. 根据 Content-Type 解析 JSON 请求体（JSON 格式错误 → error）；
//  2. 按 userRequest 上的 binding tag 执行字段校验（校验失败 → error）。
//
// 两种情况统一返回 400 Bad Request，并附带具体错误信息。
// 创建成功返回 201 Created，响应体包含存储层分配的自增 ID。
func (h *UserHandler) create(c *gin.Context) {
	var req userRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	u, err := h.store.Create(c.Request.Context(), req.toUser())
	if err != nil {
		writeStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, u)
}

// update 处理 PUT /users/:id，全量更新用户。
//
// 校验顺序很重要：
//  1. 先校验 ID 格式（不合法 → 400，避免无意义的请求体解析）；
//  2. 再校验请求体（不合法 → 400）；
//  3. 最后检查用户是否存在（不存在 → 404）。
//
// 更新成功返回 200 和更新后的完整用户。
func (h *UserHandler) update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}

	var req userRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	u, err := h.store.Update(c.Request.Context(), id, req.toUser())
	if err != nil {
		writeStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

// delete 处理 DELETE /users/:id，删除用户。
//
// 删除成功返回 204 No Content，按 HTTP 语义不携带响应体；
// 用户不存在返回 404；
// 路径参数非法返回 400（由 parseID 处理）。
func (h *UserHandler) delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.store.Delete(c.Request.Context(), id); err != nil {
		writeStoreError(c, err)
		return
	}
	// 204 表示操作成功但无内容返回，比 200 + 空 JSON 更符合 REST 惯例。
	c.Status(http.StatusNoContent)
}

func writeStoreError(c *gin.Context, err error) {
	if errors.Is(err, ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	log.Printf("user store error: %v", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
}

// parseID 读取并校验路径参数 :id。
//
// 合法条件是：能被 strconv.ParseInt 解析为 int64，且大于 0。
// 负数、0、非数字（如 "abc"）、超出 int64 范围的值都会被拒绝。
//
// 失败时它会自行写入 400 响应并返回 ok=false；
// 成功时返回解析后的 ID 和 true。
// 这种"校验与响应一起完成"的辅助函数让各处理器保持简洁，
// 但也要求调用方在 ok=false 时立即 return。
func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return 0, false
	}
	return id, true
}
