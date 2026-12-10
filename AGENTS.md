# Agent engineering rules

## Verification

- Use `make verify` for local verification. Do not treat root-level `go test ./...` as sufficient: this is a multi-module workspace.
- `scripts/foreach-go-module.sh` iterates every module listed in `go.work`.
- Use `scripts/tidy-go-module.sh <module-dir>` for `go mod tidy`. Plain `go mod tidy` does not correctly resolve unreleased workspace modules.
- Use `make proto-verify` after editing files under `iot-platform/*/proto`.

## Multi-module workspace

- `go.work` is committed and is the canonical development/CI workspace.
- Internal modules use `v0.0.0` requirements. Do not commit `replace` directives in module `go.mod` files.
- Workspace-level replacements in `go.work` are intentional so unreleased internal modules resolve locally.
- Do not create version tags for internal modules until a module is consumed outside this repository.

## Architecture boundaries

- `shared/*` is product-neutral and must not import `iot-platform/*`.
- `iot-platform/contracts` contains hot-path contracts only and must not depend on service or infrastructure code.
- `iot-platform/controlapi` is separate because Kratos HTTP generated bindings require Kratos.
- `iot-platform/pipeline` is pure logic: no Kafka, PostgreSQL, Valkey, object storage, Kratos, or `shared/platform` imports.
- `iot-access`, `iot-core`, and `iot-data` must not import each other.
- A future `monitoring/` tree must consume public contracts/clients only, never IoT service internals.
- Run `scripts/check-architecture.sh` after dependency or package changes.

## Service entrypoint structure

- `cmd/<service>/main.go` stays thin: define build metadata and make one `os.Exit(platformapp.Main[...])` call whose only inputs are build metadata, the service `Definition`, and `Assemble`; no flag/config/signal/server logic.
- `shared/platform/app` owns bootstrap (flags, config load, logger, signals, exit codes) and lifecycle supervision (ordered start, reverse-order stop, error propagation).
- Service wiring lives in `internal/app` (`Config` struct + `Definition` + `Assemble` function) with manual dependency injection.
- Components registered with the supervisor implement an explicit lifecycle: `Start(ctx) error` returns after the component is ready or startup fails, `Wait() error` reports later exit, and `Stop(ctx) error` shuts down. Blocking transports such as Kratos servers are registered through thin adapters with externally observable readiness probes.

## Configuration ownership

- `shared/platform/config` is mechanism-only: strict YAML loading, explicit environment binding, validation helpers, and scalar types such as `Duration`. It must not define concrete service or infrastructure YAML schema types.
- Each service owns its complete process configuration schema in `internal/app`: `Config`, `DefaultConfig`, `Validate`, the `Runtime` mapping, and `Definition`.
- `shared/platform/app` consumes only the abstract `RuntimeConfig` produced by a service `Definition`; it must not know service YAML keys.
- Constructor parameter types in shared infrastructure packages are named `Options` and are not serialized configuration schema; do not add `yaml` or `env` tags to them.
- Configuration precedence is service defaults < YAML file < explicitly tagged environment variables. Unknown YAML keys fail startup. `-config` is required.
- Service name and version are code/build metadata, not YAML configuration keys.
- Secrets come from explicit environment or secret-manager injection; real secrets must not be committed.
- Process configuration is immutable after startup. Tenant/product/business configuration belongs in the control plane, not service YAML.

## Hot-path discipline

- Use bounded channels/queues and fixed worker pools; do not spawn a goroutine per message.
- Batches flush by count, bytes, and time. Flush errors propagate; offsets are not advanced before durable handling.
- `TryAdd`/`TrySubmit` are the explicit rejection paths for overload; blocking `Add`/`Submit` provide natural backpressure.
- No GORM. PostgreSQL access uses pgx/sqlc when implemented.
- No per-point PostgreSQL, Valkey, JSON, or object-storage operations in hot paths.
- Kafka partition keys for device telemetry should use `tenantId + deviceId` when producers are implemented.

## Protobuf

- Protobuf is the schema source of truth.
- Generated Go/OpenAPI artifacts are committed and checked for drift in CI.
- `protoc-gen-go-http/v3` is pinned by exact pseudo-version; never use `@latest`.
- Do not manually edit files under `iot-platform/*/gen`.
- `buf breaking` is bootstrapped only until the first baseline exists on `develop`; afterwards breaking changes fail CI.

## 定版决策（用户确认，不可回退）

- 依赖注入：**手动注入，禁止 wire**
- TimescaleDB 时序库定版；ADR-16 国产化切换要求已撤销
- Kratos v3 proto-first 主路线成立（证据：poc/kratos/RESULTS.md）

## 关键陷阱（POC 实证）

- Kratos v3 默认 application/json codec 是标准库 encoding/json（snake_case tag），camelCase 契约字段**静默丢弃**。所有服务必须 import `shared/platform/httpkit`（canonical codec 覆盖 + 统一错误编码器），iot-core 已接线验证
- OpenAPI 生成缺陷：oneof 无结构化联合、错误 schema/security schema/SSE media type 缺失；enum 已通过 `enum_type=string` 生成器选项解决。后处理修正器已确认延期（见"延期事项"），不再阻塞任何前端类型链

## 垂直切片待办（按序）

1. W1 设备模拟器 + MQTT 接入链：模拟器（批量/乱序/补传/重复/时钟漂移）、EMQX HTTP 认证、共享订阅、硬编码 mqtt-json codec，输出带服务端 tenant 身份的 CanonicalBatch
2. W2 完整处理管线 + Kafka 生产；MQTT ack 以 Kafka 持久化结果为准
3. W3 Kafka 消费、TimescaleDB 批量写入、Valkey 最新值缓存
4. errors.proto 平台错误契约（W4 前完成）：按设计文档 11.5 分层错误码枚举 + ErrorBody message 定义（错误 body 入 proto，为 proto 直出 TS 链提供类型源）；落点 contracts/controlapi 待定——注意 contracts 架构边界限定热路径契约，错误契约不算热路径
5. W4 历史/最新值查询 API、curl 验收及端到端测试

注：docker-compose 依赖环境已升级为 Kafka KRaft/TimescaleDB/EMQX/Valkey/S3

## 延期事项（已确认的 backlog）

- **OpenAPI 后处理修正器**：OpenAPI 对外交付物承诺维持（设计文档第 11 章），但优先级降级——第一个外部集成商接入前补齐即可，不进 I1。控制台前端不消费 OpenAPI 链
- **控制台前端类型链**：方向为 proto 直出 TS（候选 protobuf-es/protoc-gen-es），消灭 oneof 根因。控制台开工时用小 POC 定版：wire 互操作冒烟（int64/enum/bytes/oneof/timestamp）+ REST client 策略（protoc-gen-es 只生成消息类型不生成 client，需手写薄封装或评估 protoc-gen-grpc-gateway-ts）
