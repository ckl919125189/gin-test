package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// NewRouter 构建路由，便于在 main 和测试中复用。
// 传入的 middleware 会在业务路由之前生效（例如 gin.Logger()）。
func NewRouter(store *UserStore, middleware ...gin.HandlerFunc) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware...)

	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "gin-test is running"})
	})

	NewUserHandler(store).Register(r.Group("/api"))

	return r
}
