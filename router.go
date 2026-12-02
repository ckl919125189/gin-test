package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// 本文件负责组装中间件和路由。
//
// 把路由构建从 main 中抽离出来，是为了让测试可以直接拿到一个
// 完整的 *gin.Engine，用 httptest 发起请求，而无需真正监听端口。

// NewRouter 构建并返回一个可直接使用的 Gin 引擎。
//
// 中间件执行顺序为：Recovery → 传入的 middleware → 业务处理器。
// 因此 gin.Logger() 这类中间件必须在注册路由之前 Use；
// 如果在路由注册后再调用 r.Use，对已注册的路由不会生效。
//
// 参数：
//   - store：用户存储实例。测试时可注入独立实例，保证用例之间互不影响；
//   - middleware：可选的 Gin 中间件。main 中传入 gin.Logger() 输出访问日志；
//     测试中不传，保持测试输出干净。
//
// 路由约定：业务接口统一挂载在 /api 路由组下。
func NewRouter(store *UserStore, middleware ...gin.HandlerFunc) *gin.Engine {
	// gin.New() 创建一个不带默认中间件的空引擎；
	// 与 gin.Default() 不同，它不会自动添加 Logger 和 Recovery，
	// 让我们可以显式控制中间件的种类和顺序。
	r := gin.New()

	// Recovery 放在最前面：即使某个处理器发生 panic，
	// 也会被捕获并返回 500，而不是让整个进程崩溃退出。
	r.Use(gin.Recovery())

	// 追加调用方传入的中间件（例如访问日志）。
	// 可变参数让测试可以完全不传，避免日志污染测试输出。
	r.Use(middleware...)

	// 根路径作为健康检查接口，启动后可用 curl http://localhost:8080/ 快速验证。
	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "gin-test is running"})
	})

	// 用户接口统一放在 /api 分组下。
	// 未来要加版本号（如 /api/v1）或统一鉴权中间件，只需修改这一处。
	NewUserHandler(store).Register(r.Group("/api"))

	return r
}
