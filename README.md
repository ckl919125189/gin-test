# gin-test

基于 [Gin](https://github.com/gin-gonic/gin) 的 Go Web 框架练习 / 测试项目。

## 环境要求

- Go 1.27.3+
- Git
- MySQL 5.7+ / 8.0+

## 快速开始

```bash
# 下载依赖
go mod download

# 运行
go run .
```

应用启动时会自动创建 `gin_test` 数据库和 `users` 表，服务默认监听
`http://localhost:8080`，可用以下命令验证：

```bash
curl http://localhost:8080/
```

## MySQL 配置

连接参数可通过环境变量覆盖，未设置时使用项目默认值：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `MYSQL_HOST` | `home.civil3.xyz` | MySQL 主机 |
| `MYSQL_PORT` | `3306` | MySQL 端口 |
| `MYSQL_USER` | `root` | 用户名 |
| `MYSQL_PASSWORD` | 任务配置值 | 密码 |
| `MYSQL_DATABASE` | `gin_test` | 数据库名 |
| `MYSQL_MAX_OPEN_CONNS` | `20` | 最大连接数 |
| `MYSQL_MAX_IDLE_CONNS` | `10` | 最大空闲连接数 |
| `MYSQL_CONN_MAX_LIFETIME` | `30m` | 连接最长复用时间 |
| `MYSQL_CONN_MAX_IDLE_TIME` | `5m` | 连接最长空闲时间 |

生产环境建议通过环境变量或密钥管理服务提供密码：

```bash
MYSQL_PASSWORD='your-password' go run .
```

进程内通过 `GetDB()` 获取唯一的 `*sql.DB` 单例。`database/sql` 自带并发安全
连接池，内部会在请求结束后归还连接，不会为每次 CRUD 新建连接。连接池默认：

- 最大打开连接数 20
- 最大空闲连接数 10
- 单连接最长生命周期 30 分钟
- 单连接最长空闲时间 5 分钟
- 建立、读取、写入超时均为 5 秒

首次连接时会执行 `CREATE DATABASE IF NOT EXISTS` 和
`CREATE TABLE IF NOT EXISTS`，重复启动不会清空已有数据。

## API 接口

数据保存在 MySQL 的 `gin_test.users` 表中。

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
├── database.go      # MySQL 单例连接池、建库建表
├── mysql_store.go   # MySQL 用户 CRUD 实现
├── store.go         # 存储接口及测试用内存实现
├── store_test.go    # 存储层单元测试
├── handler_test.go  # HTTP 接口测试（httptest）
├── go.mod           # 模块定义
├── go.sum           # 依赖校验
└── README.md
```

## License

MIT
