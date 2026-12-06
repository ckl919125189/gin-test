// main.go 是程序的入口。
//
// 整体启动流程：
//  1. 设置 Gin 运行模式；
//  2. 获取 MySQL 单例连接池并创建用户存储；
//  3. 创建路由并附带访问日志中间件；
//  4. 监听 8080 端口并阻塞运行，直到进程退出或监听失败。
package main

import (
	"context"
	"log"
	"time"

	"github.com/gin-gonic/gin"

	"gin-test/internal/app"
)

func main() {
	// ReleaseMode 关闭 Gin 的调试输出（例如每次启动时打印路由表），
	// 避免生产式运行产生大量调试日志。
	// 本地排查路由问题时可以临时改为 gin.DebugMode。
	gin.SetMode(gin.ReleaseMode)

	// 首次连接时自动创建数据库和 users 表；GetDB 返回进程级单例连接池。
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := app.GetDB(ctx)
	if err != nil {
		log.Fatalf("connect MySQL: %v", err)
	}
	defer func() {
		if err := app.CloseDB(); err != nil {
			log.Printf("close MySQL: %v", err)
		}
	}()

	store, err := app.NewMySQLUserStore(db)
	if err != nil {
		log.Fatalf("create MySQL store: %v", err)
	}

	// NewRouter 注入 MySQL 存储，并把 gin.Logger() 作为可选的访问日志中间件。
	r := app.NewRouter(store, gin.Logger())

	// 打印监听地址，方便本地调试和复制。
	log.Println("listening on http://localhost:8080")

	// Run 内部会调用 http.ListenAndServe 并阻塞当前 goroutine。
	// 正常情况下它不会返回；只有监听失败（例如端口被占用）时才会返回错误，
	// 此时用 log.Fatalf 输出原因并以非零状态码退出。
	if err := r.Run(":8080"); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}
