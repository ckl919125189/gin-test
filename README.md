# gin-test

基于 [Gin](https://github.com/gin-gonic/gin) 的 Go Web 框架练习 / 测试项目。

## 环境要求

- Go 1.21+
- Git

## 快速开始

```bash
# 克隆仓库
git clone https://github.com/ckl919125189/gin-test.git
cd gin-test

# 初始化模块并安装 Gin
go mod init gin-test
go get -u github.com/gin-gonic/gin

# 运行
go run .
```

服务默认监听 `http://localhost:8080`，可用以下命令验证：

```bash
curl http://localhost:8080/
```

## API 接口

数据保存在内存中（不涉及数据库），重启服务后数据清空。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/users` | 获取用户列表 |
| GET | `/api/users/:id` | 获取单个用户 |
| POST | `/api/users` | 创建用户 |
| PUT | `/api/users/:id` | 更新用户 |
| DELETE | `/api/users/:id` | 删除用户 |

请求体示例（`name`、`email` 必填，`age` 取值 0–150）：

```json
{
  "name": "Alice",
  "email": "alice@example.com",
  "age": 30
}
```

```bash
# 创建
curl -X POST http://localhost:8080/api/users \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice","email":"alice@example.com","age":30}'

# 查询列表
curl http://localhost:8080/api/users

# 更新
curl -X PUT http://localhost:8080/api/users/1 \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice Smith","email":"alice.smith@example.com","age":31}'

# 删除
curl -X DELETE http://localhost:8080/api/users/1
```

响应状态码：创建成功 `201`，校验失败 / 非法 ID `400`，用户不存在 `404`，删除成功 `204`。

## 常用命令

| 命令 | 说明 |
| --- | --- |
| `go run .` | 启动开发服务器 |
| `go build -o gin-test .` | 编译二进制 |
| `go test ./...` | 运行全部测试 |
| `go mod tidy` | 整理依赖 |

## 项目结构

```
.
├── main.go          # 程序入口，启动 HTTP 服务
├── router.go        # 路由注册，便于测试复用
├── handler.go       # HTTP 处理器（参数校验、响应）
├── store.go         # 并发安全的内存存储
├── store_test.go    # 存储层单元测试
├── handler_test.go  # HTTP 接口测试（httptest）
├── go.mod           # 模块定义
├── go.sum           # 依赖校验
└── README.md
```

## License

MIT
