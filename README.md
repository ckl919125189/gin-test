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
| `go test -race ./tests/...` | 运行单元测试并检测数据竞争 |
| `go mod tidy` | 整理依赖 |

## GitHub Actions 自动化测试

每次向 GitHub 推送代码，或创建、更新发往 `main` 的 Pull Request 时，
`.github/workflows/apifox-tests.yml` 会自动：

1. 启动一次性 MySQL 8.0 容器；
2. 编译并启动 API 服务；
3. 等待健康检查通过；
4. 通过 Newman 执行 `apifox/gin-test.postman_collection.json` 中的全部
   Apifox 兼容测试用例；
5. 上传 JUnit 测试报告和 API 服务日志。

任一接口断言失败或 API 无法启动时，工作流都会失败。数据库仅用于当前工作流，
不需要在 GitHub 中配置数据库密码。也可以在 GitHub 仓库的 **Actions** 页面手动
选择 **Apifox API Tests** 并点击 **Run workflow**。

本仓库的 `main` 分支已启用保护规则，并将 **Run Apifox collection** 设为必需
状态检查。Apifox 工作流未通过时，GitHub 会阻止 PR 合并到 `main`。

## GitHub Actions 安全扫描

`.github/workflows/codeql.yml` 会在以下场景使用 CodeQL 扫描 Go 代码：

1. 向任意分支推送代码；
2. 创建或更新发往 `main` 的 Pull Request；
3. 每周一自动重新扫描，以应用更新后的 CodeQL 查询规则；
4. 在 Actions 页面手动运行 **CodeQL Security Scan**。

扫描使用 `security-extended` 查询集，覆盖 SQL/命令注入、路径遍历、SSRF、
开放重定向、凭据泄露、不安全加密等常见静态安全风险。结果会自动上传到仓库
**Security → Code scanning**，便于查看告警、误报和历史趋势。

每次运行还会生成并保留 30 天的 **codeql-vulnerability-report** Actions 产物：

- `CodeQL-vulnerability-report.md`：包含严重程度统计、规则汇总、问题位置和修复文档链接；
- `summary.md`：同时展示在本次 Actions 运行页面摘要中的精简报告；
- `*.sarif`：原始 SARIF 结果，可用于其他安全平台或二次分析。

严重程度优先使用 CodeQL 的 `security-severity` 分值映射为 Critical、High、
Medium、Low。发现漏洞时扫描仍会完成并生成报告，不会默认阻止构建。如需按告警
严重程度阻断合并，可启用 Code Scanning merge protection，或在后续增加一个按
报告阈值决定退出码的检查步骤；仅将本工作流设为必需检查只会阻止扫描执行失败。

## 项目结构

```
.
├── main.go          # 程序入口，启动 HTTP 服务
├── internal/app/
│   ├── router.go    # 路由注册，便于测试复用
│   ├── handler.go   # HTTP 处理器（参数校验、响应）
│   ├── database.go  # MySQL 单例连接池、建库建表
│   ├── mysql_store.go # MySQL 用户 CRUD 实现
│   └── store.go     # 存储接口及测试用内存实现
├── tests/
│   ├── handler_test.go     # HTTP 接口测试（httptest）
│   ├── store_test.go       # 存储层单元测试
│   └── mysql_store_test.go # MySQL 存储层单元测试（sqlmock）
├── go.mod           # 模块定义
├── go.sum           # 依赖校验
└── README.md
```

## License

MIT
