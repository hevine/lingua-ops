---
name: api-contract
description: 修改 /api/* 接口、服务数据模型或前端调用时使用；约束 Go handler、domain 结构、types.ts 与消费页面之间的一致性。
appliesTo: internal/api/**, internal/domain/**, web/src/api/**, web/src/pages/**
---

# API 契约

## 不变量
- 所有 JSON 响应都走 `httpx.Envelope`：成功为 `{ "data": ... }`，失败为 `{ "error": { "code", "message" } }`；不要在 handler 里手写裸 JSON 或自造错误体。
- 路由统一在 `internal/api/api.go` 的 `register` 里用 Go 1.22 的 `"METHOD /api/..."` 模式注册；不要在别处新增第二套 mux。
- 已发布字段只增不改：不改既有 JSON 字段名与类型，新增字段用 `omitempty` 并补齐 `domain` 结构体与 TS 类型。
- JSON 字段一律 camelCase（Go 侧用 `json` tag 显式声明），与 `web/src/api/types.ts` 保持同名。
- 前端只通过 `web/src/api/client.ts` 的 `api` 对象发请求，页面里不直接 `fetch`；错误统一由 `ApiError` 承载。

## 必读文件
1. `internal/api/api.go` —— 路由注册、handler 写法、`httpx.OK` / `httpx.Fail` 的用法。
2. `internal/domain/domain.go` —— `Service` / `Runtime` / `Health` 等对外结构，改动从这里开始。
3. `web/src/api/types.ts` —— 前端类型是契约的镜像，字段必须逐一对应。
4. `web/src/api/client.ts` —— `api` 对象的方法签名与响应泛型。
5. `web/src/pages/` —— 字段的真实消费方；新增字段要接到页面上，否则改动无意义。

## 完成标准
- [ ] `go vet ./...` 通过
- [ ] `go test ./...` 通过；新增分支有表驱动用例
- [ ] `cd web && npx tsc --noEmit` 通过
- [ ] `internal/domain/domain.go`、`web/src/api/types.ts`、`client.ts`、消费页面四处字段一致
- [ ] 若改动进入前端产物：执行 `make build`，确认 `internal/webui/dist` 已更新（否则二进制里仍是旧 UI）

## 验证示例

```sh
# 服务启动后（make run）
curl -s http://127.0.0.1:8787/api/services/grammar-checker | jq '.data | {id, name, version}'
```

```json
{
  "data": {
    "id": "grammar-checker",
    "name": "语法批改模型",
    "version": "v3.8.2"
  }
}
```
