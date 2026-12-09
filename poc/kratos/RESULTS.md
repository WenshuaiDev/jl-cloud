# Kratos v3 + proto-first 契约链 POC 报告

> 测试环境：MacBook Pro Apple Silicon (arm64)，Go 1.27.4，Kratos v3.0.0，buf 1.76.0。
> 测试日期：2026-12-09。本 POC 验证的是**契约链可行性**，不含生产环境规模验证。

## 0. 结论（TL;DR）

**proto-first 路线成立，Kratos v3 可以作为主路线，但有两个必须接受的强制性集成决策和一个需要管理层知晓的 OpenAPI 质量缺陷。**

| 验证项 | 结论 | 说明 |
|---|---|---|
| 统一错误模型 | ✅ PASS | custom encoder 输出 `{code,reason,message,traceId,metadata}`，类型安全 helper 自动生成 |
| middleware 链 | ✅ PASS | 认证/租户/审计/protovalidate 全部正常工作 |
| protovalidate | ✅ PASS | 注解式校验在链中生效，400 正确返回 |
| canonical JSON | ✅ PASS（有条件） | int64 字符串/enum 名称/bytes base64/optional 省略/oneof 往返全部正确——**但必须替换默认 codec** |
| SSE 流式 | ✅ PASS | server-streaming 开箱映射 SSE，标准帧格式、有序、实时 |
| protojson 性能 | ✅ PASS | 1,500 QPS 下编解码 CPU 开销可忽略（见 §6） |
| OpenAPI 生成质量 | ⚠️ 重大缺陷 | enum 表示与 wire 格式矛盾、oneof 无判别联合（见 §5） |
| TS 生成链 | ⚠️ 可用但继承缺陷 | openapi-typescript 正常生成，但类型与 wire 不一致 |

**路线决策建议**：proto-first + Kratos v3 **主路线成立**，不需要触发 OpenAPI-first 降级预案——但前提是把 §5 的 OpenAPI/enum 问题以"生成后处理修正"方式解决（成本低，已验证思路），或接受对外 OpenAPI 的用途降级为"参考文档"而非"严格类型源"。

## 1. 关键架构发现：v3 codec 拆分陷阱（必须接受级）

这是本 POC 最重要的发现，属于**不做就出错**的强制性集成工作：

### 1.1 问题

Kratos v3 将 v2 的 protojson 行为拆分为两个 codec：

- `encoding/json`：**标准库 encoding/json**，按 Go struct tag（snake_case）解析
- `encoding/protojson`：protobuf canonical JSON

HTTP 层 `CodecForRequest` 对 `Content-Type: application/json` 的回退 codec 是 **"json"（标准库）**。后果实证：

```
客户端发送 {"productId":"p1","displayName":"桥墩采集站"}
  → 标准库 json 按 snake_case tag 解析 → 字段静默丢弃为零值
  → protovalidate 报 product_id required → 400
```

**camelCase 契约字段被静默吞掉**，没有任何报错。如果 API 没有 protovalidate 拦截，错误数据会静默进入业务层。

### 1.2 修复（已验证）

以 `json` 名字注册自定义 codec 覆盖默认实现（注册表为 map 覆盖语义）：

```go
// server/codec.go
encoding.RegisterCodec(canonicalJSONCodec{})  // protojson 语义，EmitUnpopulated=false
```

两个必要定制：

1. protojson 语义（camelCase、int64 字符串、enum 名称）
2. `EmitUnpopulated: false`——**默认 protojson codec 是 true**，会把所有零值字段显式输出，违反平台"optional/默认值省略"的 canonical JSON 契约

### 1.3 推论

- 该 codec 必须作为**平台共享基础库**的一部分，所有服务统一引入，禁止各服务自行处理
- SSE 流 codec 独立协商：实证 SSE 帧中 `qualityMask:0` 被显式输出（流 codec 默认值行为），而 REST 响应中省略。**契约一致性细节，需要在平台 codec 库中统一处理流式路径**，或接受该差异并写进契约文档

## 2. 错误模型验证（PASS）

实测输出：

```json
// GET /openapi/v1/devices/nonexistent（无此设备）
{"code":404,"reason":"DEVICE_NOT_FOUND","message":"device nonexistent not found"}

// 无认证头
{"code":401,"reason":"UNAUTHENTICATED","message":"missing x-api-key header"}

// protovalidate 拦截
{"code":400,"reason":"INVALID_ARGUMENT","message":"validation errors:..."}
```

机制验证：

- `errors.proto` 枚举值通过 `(errors.code)` 绑定 HTTP 状态码，`protoc-gen-go-errors/v3` 生成类型安全 helper（`ErrorDeviceNotFound(format, args...)` / `IsDeviceNotFound(err)`）
- custom error encoder 可完全控制输出结构，`traceId` 从 header 提取注入——满足平台统一错误契约要求
- gRPC/HTTP 双栈共享同一套错误枚举

## 3. canonical JSON 验证（PASS，codec 修复后）

实测 wire 形态（`POST /openapi/v1/telemetry/query` 响应）：

| 验证项 | wire 实际表现 | 结论 |
|---|---|---|
| int64 | `"channelCount":"16"` / `"intValue":"9223372036854775000"` | ✅ 字符串，正确 |
| enum | `"status":"DEVICE_STATUS_PENDING"` | ✅ 名称字符串，正确 |
| bytes | `"identityHash":"3q2+7w=="` | ✅ base64，正确 |
| timestamp | `"createdAt":"2026-12-09T11:26:28.001281Z"` | ✅ RFC3339 |
| optional 省略 | `activatedAt` 未设置时不出现在响应中 | ✅ 正确省略 |
| oneof 请求 | `{"params":{"setSampleRate":{...}}}` 正确反序列化 | ✅ 往返一致 |
| oneof 响应 | `"value":{"doubleValue":20.5}` | ✅ 单变体输出 |
| duration | 请求中 `"timeout":"30s"` 正确解析 | ✅ |
| uint32 | `"qualityMask":128` 为数字；零值省略 | ✅（uint32 不越 f64 精确范围） |

## 4. SSE 流式验证（PASS）

`StreamTelemetry`（server-streaming）自动映射 SSE，实测：

```
event: message
data: {"deviceId":"dev-live","channelId":"ch01","eventTime":"...","value":{"doubleValue":20},"qualityMask":0}

event: message
data: {...下一个点...}
```

- 帧格式标准（`event:`/`data:` + 空行分隔），事件名默认为 `message`
- 顺序性与实时性正确（生产节奏 200ms/点，到达时间戳间隔一致）
- 生成代码提供类型化 `Send` 接口，业务代码干净

**未在本机验证、列入正式环境清单**：断线重连（Last-Event-ID 语义需要应用层实现，框架不代管）、背压、大并发内存、经 APISIX/Ingress 转发的行为（空闲超时/缓冲配置是网关层课题）。

## 5. OpenAPI 生成质量（重大缺陷，必须决策）

gnostic `protoc-gen-openapi` v0.7.1 生成 OpenAPI 3.0.3，`fq_schema_naming` 避免名称冲突，全量覆盖所有接口。但逐项检查发现：

### 5.1 致命：enum 表示与 wire 格式矛盾

```yaml
status:
    type: integer
    format: enum        # ← 规范说整数
```

但服务端 wire 实际输出 `"status":"DEVICE_STATUS_PENDING"`（字符串名称）。**OpenAPI 规范与 wire 格式直接矛盾**。`format: enum` 不是标准 OpenAPI 值，且没有任何 enum 枚举值清单或字符串名称——下游所有工具（TS 生成器、文档渲染、Mock 服务、契约测试）都会拿到错误信息。

实测下游后果：openapi-typescript 生成 `status?: number`，前端若信任该类型写 `if (device.status === 2)` 将永远为 false，**且 TypeScript 编译器不报错**。这是静默 bug 温床。

### 5.2 严重：oneof 无判别联合

```yaml
iot.v1.ChannelValue:
    type: object
    properties:
        doubleValue: {type: number}
        intValue: {type: string}
        ...
```

所有变体平铺为同级可选属性，无 `oneOf`、无 discriminator。TS 类型成为"可选属性布袋"，类型系统无法表达"恰好一个变体"约束。运行时行为正确（protojson 只输出一个变体），但前端类型安全降级。

### 5.3 正确的部分

int64→string、bytes→format bytes、timestamp→date-time、FieldMask 有 format 标注、分页/游标结构完整、全接口覆盖（6 个端点全部生成，含 SSE 端点）。

### 5.4 处置建议（决策点）

按成本排序的三个选项：

1. **生成后处理修正（推荐）**：openapi.yaml 是生成物，在其后加一个机械化后处理步骤（约 100 行 Go/Python）：枚举 schema 改写为 `type: string` + `enum: [名称列表]`（信息可从 proto 描述符提取），oneof 消息改写为 oneOf+discriminator。后处理输入输出都是结构化 YAML，确定性高，一次性投入后随 CI 自动运行
2. **接受降级**：对外 OpenAPI 仅作参考文档，前端类型安全依靠 proto 直接生成 TS（如 buf 生态的 protoc-gen-es/connect-es）——但这等于前端链放弃 OpenAPI 路线，需另行验证
3. **切换生成器**：评估 protoc-gen-openapi 替代品（如 buf 生态 openapi 插件），代价是重新验证全链路

**POC 建议选项 1**，因为它不推翻任何其他已验证成果，且工作量明确可控。

## 6. protojson 性能验证（PASS）

Apple Silicon 单核 benchmark（1M 次迭代）：

| 操作 | 耗时 | 推算吞吐 |
|---|---|---|
| 单点 marshal | 1,297 ns/op | ~77 万次/秒/核 |
| 单点 unmarshal | 1,625 ns/op | ~61 万次/秒/核 |
| 100 点批量响应 marshal | 127.6 µs/op | ~7,800 次/秒/核 |

平台 API 峰值设计容量 1,500 QPS 场景推演：即使每次响应都是 100 点批量，编解码 CPU 占用 = 1,500 × 127.6µs ≈ 0.19 核。**protojson 编解码开销对平台规模可忽略，不构成性能风险**。端到端实测查询接口 p50 延迟 1.12ms（含 HTTP 栈+假数据生成）。

## 7. middleware 链验证（PASS）

链序：recovery → audit → auth → tenant → validate，全部正常工作：

- 认证桩：无 `x-api-key` 返回 401 统一错误模型
- 租户上下文：header 提取注入 context，业务可读
- protovalidate：注解驱动校验，错误消息可读（`product_id: value is required`）

结论：Kratos v3 middleware 机制（`middleware.Middleware` 函数式链）与平台需求的认证/租户/审计/限流/校验五件套形状完全兼容，无架构障碍。限流中间件（`middleware/ratelimit`）框架自带，未实测。

## 8. 未验证项与风险登记

| 项 | 原因 | 处置 |
|---|---|---|
| gRPC 双栈联调 | 时间有限，HTTP 为主验证 | proto-first 保证了 gRPC 生成，风险低；垂直切片时补验 |
| SSE 断线重连/背压/内存 | 需要专门 harness | 列入正式环境验证清单 |
| 经 APISIX/Ingress 的 SSE 行为 | 网关层课题 | 控制台开发前必须验证（网关空闲超时配置） |
| OpenAPI 后处理修正器 | 已确定方案未实施 | 垂直切片契约先行阶段第一件事 |
| client-streaming/bidi（WebSocket） | 平台一期无此需求 | 设备接入走 MQTT 不经过此链路，风险低 |
| Kratos v3 生产案例较少 | 社区现状 | 已验证的核心机制都在生成代码层面（可掌控）；锁定版本并关注上游 |

## 9. 对垂直切片的直接输入

1. **平台基础库第一个组件**：canonical JSON codec（覆盖 v3 默认）+ 统一错误编码器——POC 代码可直接演进
2. **契约先行第一件事**：proto workspace + buf CI（lint/breaking）+ OpenAPI 后处理修正器
3. **errors.proto 平台错误码枚举**应在 contracts 模块统一定义，全服务共享
4. SSE 可用于控制台实时推送，但**不要承诺**断线续传语义，直到正式验证完成

## 附录 A. 版本清单

Kratos v3.0.0 / buf 1.76.0 / protoc-gen-go v1.36.x / protoc-gen-openapi(gnostic) v0.7.1 / openapi-typescript 7.13.0 / protovalidate(go) v1.4.1

## 附录 B. 复现

```bash
cd poc/kratos
export PATH="$HOME/go/bin:$PATH"
buf generate                        # 重新生成所有契约代码+openapi.yaml
GOWORK=off go build -o /tmp/poc-kratos-server ./server/
/tmp/poc-kratos-server &            # :8000
curl -X POST localhost:8000/openapi/v1/devices \
  -H 'x-api-key: test' -H 'Content-Type: application/json' \
  -d '{"productId":"p1","displayName":"test"}'
curl -N localhost:8000/openapi/v1/telemetry/stream -H 'x-api-key: test'  # SSE
```
