// main.go 是程序的入口。
//
// 整体启动流程：
//  1. 设置 Gin 运行模式；
//  2. 创建内存存储和路由（附带访问日志中间件）；
//  3. 监听 8080 端口并阻塞运行，直到进程退出或监听失败。
package main

import (
	"log"

	"github.com/gin-gonic/gin"
)

func main() {
	// ReleaseMode 关闭 Gin 的调试输出（例如每次启动时打印路由表），
	// 避免生产式运行产生大量调试日志。
	// 本地排查路由问题时可以临时改为 gin.DebugMode。
	gin.SetMode(gin.ReleaseMode)

	// NewUserStore 创建一个空的内存存储；
	// NewRouter 注入该存储，并把 gin.Logger() 作为可选的访问日志中间件。
	r := NewRouter(NewUserStore(), gin.Logger())

	// 打印监听地址，方便本地调试和复制。
	log.Println("listening on http://localhost:8080")

	// Run 内部会调用 http.ListenAndServe 并阻塞当前 goroutine。
	// 正常情况下它不会返回；只有监听失败（例如端口被占用）时才会返回错误，
	// 此时用 log.Fatalf 输出原因并以非零状态码退出。
	if err := r.Run(":8080"); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}
