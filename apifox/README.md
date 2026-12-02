# Apifox 测试用例

本目录包含可直接导入 Apifox 的接口文档和自动化测试集合：

- `gin-test.postman_collection.json`：25 个接口请求及断言，覆盖健康检查、CRUD 主流程、创建参数校验、年龄边界、非法 ID 和 404 场景。
- `gin-test.postman_environment.json`：默认指向 `http://localhost:8080` 的本地环境。
- `gin-test.openapi.json`：OpenAPI 3.0 接口文档，可用于导入或更新 Apifox 接口定义。

## 导入 Apifox

1. 在 Apifox 中进入“项目设置 → 导入数据”。
2. 选择 Postman，上传 `gin-test.postman_collection.json`。
3. 同时导入 `gin-test.postman_environment.json`，或勾选导入预览中的环境。
4. 将环境切换为 `gin-test 本地环境`。
5. 按顺序运行整个集合。

Apifox 支持 Postman 断言脚本。集合中的 `pm.test` 会显示为测试断言，创建用户接口会把返回的 ID 写入集合变量 `userId`，后续查询、更新和删除步骤会复用它。

如需同时维护接口定义，可在“项目设置 → 导入数据”中选择 OpenAPI/Swagger，上传 `gin-test.openapi.json`。

## 本地运行

先启动 MySQL 和 API 服务：

```bash
go run .
```

再用 Newman 验证集合：

```bash
npx --yes newman run apifox/gin-test.postman_collection.json \
  -e apifox/gin-test.postman_environment.json
```

运行主流程时请保持集合顺序，不要单独运行依赖 `{{userId}}` 的请求。

## GitHub Actions

推送代码或创建发往 `main` 的 Pull Request 后，GitHub Actions 会自动启动临时
MySQL 和 API 服务，并用 Newman 执行本目录中的测试集合。也可以从 GitHub 的
**Actions → Apifox API Tests** 手动触发。测试结果和 API 日志会作为工作流产物
保存。
