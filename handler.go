package main

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// userRequest 是创建/更新用户的请求体，与存储模型分开，避免客户端指定 ID。
type userRequest struct {
	Name  string `json:"name" binding:"required"`
	Email string `json:"email" binding:"required,email"`
	Age   int    `json:"age" binding:"gte=0,lte=150"`
}

func (r userRequest) toUser() User {
	return User{Name: r.Name, Email: r.Email, Age: r.Age}
}

// UserHandler 处理用户相关的 HTTP 请求。
type UserHandler struct {
	store *UserStore
}

// NewUserHandler 创建 UserHandler。
func NewUserHandler(store *UserStore) *UserHandler {
	return &UserHandler{store: store}
}

// Register 将路由注册到给定的路由组。
func (h *UserHandler) Register(rg *gin.RouterGroup) {
	rg.GET("/users", h.list)
	rg.GET("/users/:id", h.get)
	rg.POST("/users", h.create)
	rg.PUT("/users/:id", h.update)
	rg.DELETE("/users/:id", h.delete)
}

// list 返回全部用户。
func (h *UserHandler) list(c *gin.Context) {
	c.JSON(http.StatusOK, h.store.List())
}

// get 返回指定用户。
func (h *UserHandler) get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	u, err := h.store.Get(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, u)
}

// create 创建用户。
func (h *UserHandler) create(c *gin.Context) {
	var req userRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	u := h.store.Create(req.toUser())
	c.JSON(http.StatusCreated, u)
}

// update 全量更新用户。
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
	u, err := h.store.Update(id, req.toUser())
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, u)
}

// delete 删除用户。
func (h *UserHandler) delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.store.Delete(id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// parseID 解析路径参数 id，失败时写入 400 响应并返回 false。
func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return 0, false
	}
	return id, true
}
