# Kratos v3 + proto-first 契约链 POC 报告

> 测试环境：MacBook Pro Apple Silicon (arm64)，Go 1.27.4，Kratos v3.0.0，buf 1.76.0。
> 测试日期：2026-12-09。本 POC 验证契约链可行性，不含生产规模验证。

## 0. 结论（TL;DR）

**proto-first + Kratos v3 主路线成立，不触发 chi + oapi-codegen 降级预案。**

成立前提：

1. 所有 Kratos HTTP 服务必须统一引入 `shared/platform/httpkit`，覆盖 v3 默认 `application/json` codec；
2. 对外错误契约必须使用平台 error encoder，不能暴露 Kratos 默认 `{code,reason,message,metadata}`；
3. raw OpenAPI 不能原样作为严格类型源，必须后处理 oneof/错误 schema/security schema/SSE media type；
4. enum 不需要后处理：`protoc-gen-openapi` 的 `enum_type=string` 已解决该问题。

| 验证项 | 结论 | 说明 |
|---|---|---|
| 统一错误模型 | PASS | 修正后输出 `{code,message,details,traceId}`；`code` 是业务错误码字符串 |
| middleware 链 | PASS | 认证/租户/审计/protovalidate 可组合 |
| canonical JSON | PASS（有条件） | 必须覆盖 Kratos v3 默认 JSON codec |
| SSE 流式 | PASS（基础能力） | 帧格式、顺序、实时性正确；网关/重连/背压列入正式环境验证 |
| protojson 性能 | PASS | 1,500 QPS 下编解码 CPU 开销可忽略 |
| OpenAPI enum | PASS | `enum_type=string` 生成字符串 enum，TS 得到字符串联合类型 |
| OpenAPI oneof/错误 schema/security/SSE | 缺陷确认 | 需要生成后处理或契约补偿，列入垂直切片第一项 |
| TS client 链 | PASS（机制） | `openapi.yaml -> openapi-typescript -> openapi-fetch -> TanStack Query` 类型链与真实调用已跑通 |

## 1. 关键架构发现：v3 codec 拆分陷阱

Kratos v3 将 v2 的 protojson 行为拆分为两个 codec：

- `encoding/json`：标准库 encoding/json，按 Go struct tag（snake_case）解析；
- `encoding/protojson`：protobuf canonical JSON。

HTTP 层 `Content-Type: application/json` 默认回退到标准库 `json`。后果实证：

```text
客户端发送 {"productId":"p1","displayName":"桥墩采集站"}
  -> 标准库 json 按 snake_case tag 解析
  -> camelCase 契约字段静默为零值
  -> protovalidate 报 product_id required
```

修复方式已演进为平台基础库 `shared/platform/httpkit`：以 `json` 名字注册 protojson codec，使用 `EmitUnpopulated=false`、`UseProtoNames=false`。`iot-core` 已接线；`serverinfo` 测试现在显式使用同一 encoder/codec 路径，并断言 camelCase 输出。

## 2. 错误模型验证（PASS）

平台目标是：

```json
{"code":"DEVICE_NOT_FOUND","message":"device nonexistent not found","traceId":"trc-check-final"}
```

实测响应：

```text
HTTP/1.1 404 Not Found
Content-Type: application/json; charset=utf-8

{"code":"DEVICE_NOT_FOUND","message":"device nonexistent not found","traceId":"trc-check-final"}
```

规则已经落实到 POC server 与 `shared/platform/httpkit`：

- HTTP status 只用于响应状态行；
- body `code` 是业务错误码字符串（当前由 Kratos reason 映射）；
- Kratos metadata 映射为 `details`；
- 请求带 `x-trace-id`/`x-request-id` 时继承，缺失时生成 `trc_` 前缀 ID；
- 不再向外部暴露 `reason`/`metadata` 字段；
- JSON 输出使用标准 `encoding/json` 序列化，不做手写拼接。

`protoc-gen-go-errors/v3` 能生成类型安全 helper。POC 的 proto 是实验形态；生产错误码枚举需在垂直切片中按 buf lint 与平台错误码分层重新设计后进入 contracts/controlapi，不能原样照搬。

## 3. canonical JSON 验证（PASS，codec 修复后）

实测 wire 形态：

| 验证项 | wire 实际表现 | 结论 |
|---|---|---|
| int64 | `"channelCount":"16"` / `"intValue":"9223372036854775000"` | PASS，字符串 |
| enum | `"status":"DEVICE_STATUS_PENDING"` | PASS，名称字符串 |
| bytes | `"identityHash":"3q2+7w=="` | PASS，base64 |
| timestamp | `"createdAt":"2026-12-09T11:26:28.001281Z"` | PASS，RFC3339 |
| optional 省略 | 未设置字段不出现 | PASS |
| oneof 请求/响应 | `{"doubleValue":20.5}` 单变体往返 | PASS |
| duration | `"timeout":"30s"` 可解析 | PASS |
| uint32 | `"qualityMask":128` 为数字，零值省略 | PASS |

`shared/platform/httpkit` 现在有单元测试覆盖 camelCase、enum 名称、int64 字符串、bytes base64 与零值省略。

## 4. SSE 流式验证（基础能力 PASS）

server-streaming RPC 自动映射 SSE，帧格式为：

```text
event: message
data: {"deviceId":"dev-live","channelId":"ch01",...}
```

顺序性与实时性正确，生成代码提供类型化 `Send` 接口。以下事项未在本机闭环，列入正式环境验证：

- APISIX/Ingress 转发行为、空闲超时与缓冲配置；
- 断线重连与 Last-Event-ID 语义；
- 背压、大并发内存行为。

第一根针切片不依赖 SSE，因此该风险不阻塞 I1；订阅分发/控制台实时推送前必须补验。

## 5. OpenAPI 生成质量

### 5.1 enum：已由生成器选项解决

初版 POC 未启用 `enum_type=string`，导致 enum 输出为 `type: integer, format: enum`，与 wire 字符串矛盾。复查发现 gnostic `protoc-gen-openapi` 原生支持：

```yaml
opt:
  - enum_type=string
```

修正后输出：

```yaml
status:
    enum:
        - DEVICE_STATUS_UNSPECIFIED
        - DEVICE_STATUS_PENDING
        - DEVICE_STATUS_ACTIVE
    type: string
    format: enum
```

openapi-typescript 生成：

```ts
status?: "DEVICE_STATUS_UNSPECIFIED" | "DEVICE_STATUS_PENDING" | ...
```

因此 enum **不需要后处理修正器**。`iot-platform/controlapi/buf.gen.yaml` 已采用该选项。

### 5.2 oneof：仍需后处理

raw OpenAPI 仍把 oneof 平铺为“可选属性布袋”，例如 `ChannelValue` 同时具有 `doubleValue/intValue/boolValue/...` 可选属性，TS 无法表达“恰好一个变体”。

修正目标需要精确表述：canonical protojson wire 中没有独立 discriminator 字段，因此不能伪造标准 OpenAPI discriminator。合理后处理是生成 spec-correct 的 `oneOf` 分支 schema（每个分支 required 对应变体字段），而不是改变 wire 格式。

### 5.3 其他 raw OpenAPI 缺口

以下缺口已确认，列入垂直切片的 OpenAPI 后处理/契约补偿范围：

- 错误响应 schema 缺失（当前 `default_response=false`，且 gnostic 默认错误也不是平台错误结构）；
- security scheme 与认证 header 缺失；
- SSE 端点仍写作 `application/json`，不是 `text/event-stream`。

int64、bytes、timestamp、FieldMask、分页/游标结构本身生成正确。

## 6. TypeScript client 链验证（PASS）

仓库内可复现 harness 位于 `poc/kratos/web`：

- `openapi-typescript` 生成 `schema.d.ts`；
- `openapi-fetch` 创建类型化 client；
- `client.ts` 对运行中的 POC server 完成真实调用；
- `queries.ts` 验证 TanStack Query `queryOptions` 可消费同一 client 类型链。

实测 smoke 输出：

```json
{"ok":true,"deviceId":"dev-22823000","status":"DEVICE_STATUS_PENDING","channelCount":"16"}
```

同时验证了 404 错误 body：`code` 是 `"DEVICE_NOT_FOUND"` 字符串，且没有 `reason`/`metadata` 泄漏。

## 7. protojson 性能验证（PASS）

Apple Silicon 单核 benchmark（1M 次迭代）：

| 操作 | 耗时 | 推算吞吐 |
|---|---|---|
| 单点 marshal | 1,297 ns/op | 约 77 万次/秒/核 |
| 单点 unmarshal | 1,625 ns/op | 约 61 万次/秒/核 |
| 100 点批量响应 marshal | 127.6 us/op | 约 7,800 次/秒/核 |

1,500 QPS、每次 100 点响应的推演 CPU 占用约 0.19 核。protojson 编解码不构成平台性能风险。

## 8. middleware 链验证（PASS）

链序：recovery -> audit -> auth -> tenant -> validate。认证桩、租户上下文注入、protovalidate 注解校验均工作。限流中间件未实测，正式服务接入时单独验证。

## 9. 风险登记

| 项 | 状态 | 处置 |
|---|---|---|
| gRPC 双栈联调 | 低风险未验 | 垂直切片补验 |
| SSE 网关/重连/背压 | 未验 | 订阅分发或控制台实时功能前必须验证 |
| OpenAPI oneof/错误 schema/security/SSE media type | 缺陷确认 | 垂直切片第一项实现后处理/补偿 |
| POC proto lint | 非生产形态 | errors.proto 重新设计后进入正式 contracts，不照搬 POC |
| Kratos v3 生产案例较少 | 社区风险 | 锁定版本；核心机制已通过生成代码和 HTTP 行为验证 |

## 10. 复现

```bash
cd poc/kratos
export PATH="$HOME/go/bin:$PATH"
buf generate
GOWORK=off go test ./...
GOWORK=off go build -o /tmp/poc-kratos-server ./server/
/tmp/poc-kratos-server &

curl -X POST localhost:8000/openapi/v1/devices \
  -H 'x-api-key: test' -H 'Content-Type: application/json' \
  -d '{"productId":"p1","displayName":"test"}'

curl localhost:8000/openapi/v1/devices/nonexistent \
  -H 'x-api-key: test' -H 'x-trace-id: trc-demo'

cd web
npm ci
npm run generate
npm run typecheck
npm run smoke
```
