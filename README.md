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
├── main.go      # 程序入口，注册路由
├── go.mod       # 模块定义
├── go.sum       # 依赖校验
└── README.md
```

## License

MIT
