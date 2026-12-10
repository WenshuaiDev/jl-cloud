# 物联网数据平台技术选型建议

> 版本：v1.1（草案）
> 日期：2026-12-09
> 状态：建议稿，待架构评审确认
> 修订：v1.1 将后端服务框架与契约体系修订为 Kratos v3 + proto-first
> 关联文档：[物联网数据平台总体设计方案](./iot-data-platform-design.md)

---

## 目录

- [第 1 章 选型背景与输入](#第-1-章-选型背景与输入)
- [第 2 章 结论摘要](#第-2-章-结论摘要)
- [第 3 章 前端技术选型](#第-3-章-前端技术选型)
- [第 4 章 后端主语言评估](#第-4-章-后端主语言评估)
- [第 5 章 总体技术栈](#第-5-章-总体技术栈)
- [第 6 章 Go 工程栈建议](#第-6-章-go-工程栈建议)
- [第 7 章 数据契约与序列化选型](#第-7-章-数据契约与序列化选型)
- [第 8 章 接入层选型](#第-8-章-接入层选型)
- [第 9 章 消息流与数据处理选型](#第-9-章-消息流与数据处理选型)
- [第 10 章 插件体系选型](#第-10-章-插件体系选型)
- [第 11 章 存储选型](#第-11-章-存储选型)
- [第 12 章 开放接口、安全与身份选型](#第-12-章-开放接口安全与身份选型)
- [第 13 章 边缘侧选型](#第-13-章-边缘侧选型)
- [第 14 章 可观测性与部署选型](#第-14-章-可观测性与部署选型)
- [第 15 章 性能工程约束](#第-15-章-性能工程约束)
- [第 16 章 许可证与商业化约束](#第-16-章-许可证与商业化约束)
- [第 17 章 分阶段落地组合](#第-17-章-分阶段落地组合)
- [第 18 章 POC 与验证计划](#第-18-章-poc-与验证计划)
- [第 19 章 架构决策记录建议](#第-19-章-架构决策记录建议)
- [第 20 章 待确认输入](#第-20-章-待确认输入)
- [参考资料](#参考资料)

---

# 第 1 章 选型背景与输入

## 1.1 选型对象

本文档面向通用物联网数据平台，覆盖以下技术决策：

- 前端管理控制台技术栈；
- 后端主语言与工程栈；
- 数据接入、消息流、数据处理、插件体系；
- 元数据、时序、对象、缓存、分析等存储选型；
- 开放接口、安全、边缘接入、可观测性与部署形态；
- 商业化交付相关的许可证约束；
- POC 验证计划与架构决策记录（ADR）建议。

本文档不重复总体设计方案中的业务边界、领域模型、数据契约和数据质量体系，只给出与之匹配的技术选型建议。

## 1.2 已确认的产品与技术输入

根据总体设计方案，平台的关键输入如下：

```text
行业定位：       行业无关、消费者无关的通用物联网数据平台
首要落地场景：   交通基础设施健康监测，桥梁为主，含隧道/边坡/涵洞
部署方式：       私有化/专有云优先，未来可云托管
前端技术偏好：   React
后端团队主语言： Go，同时具备 Java 能力
数据特点：       低频点值 + 高频波形块数据 + 弱网补传 + 时钟漂移
```

## 1.3 规模输入

总体设计方案以 3 年目标规模作为设计中心档：

```text
结构物数量：     3000+ 座
设备数：         5 万台
通道数：         50 万个
平均写入：       约 20,000 点/秒
峰值写入设计：   500,000 点/秒
接入连接数：     平均 5 万长连接，设计容量 20 万连接
API 查询：       平均 300 QPS，峰值 1,500 QPS
低频点值占比：   按通道数约 95%
存储主导项：     高频波形、长期归档、冷热分层
```

关键判断：

> 平台的主要瓶颈不是通用计算吞吐，而是存储增长、高频波形治理、弱网补传、数据质量处理和接入连接管理。

按设计中心档的数据处理资源估算：

```text
数据处理管线：6 节点 × 8C = 48C
峰值 500,000 点/秒摊薄后：约 10,000 点/秒/核
```

这不是必须依赖特定 JVM 技术栈才能支撑的极限计算负载。只要做到批量化、二进制编码、批量写入和受控并发，Go 完全能够承担。

## 1.4 选型原则

1. **团队主语言优先**：在保证架构能力的前提下，优先发挥 Go 团队效率；
2. **存储与 IO 优先**：优化重点放在时序库、对象存储、Kafka、批量化与压缩，而不是过度优化计算语言；
3. **契约先行**：proto 为唯一契约源，OpenAPI/AsyncAPI/TS client 为生成物，代码生成优先于手工维护 DTO；
4. **不过度引入基础设施**：不默认引入 Flink、服务网格、复杂规则引擎等重型组件；
5. **至少一次 + 幂等**：不依赖虚假的端到端 exactly-once；
6. **私有化可交付**：避免强云厂商绑定，核心组件可自托管；
7. **许可证前置审查**：商业化交付场景下，许可证是架构约束，不是上线前补充材料；
8. **一套逻辑接口，多种部署形态**：一体化部署和独立部署共享同一契约与模块边界。

---

# 第 2 章 结论摘要

## 2.1 核心结论

```text
前端：       React + TypeScript + Vite + Ant Design
后端主语言： Go
服务框架：   Kratos v3（控制面/OHS/订阅管理，不侵入数据热路径）
契约体系：   proto-first，proto 为唯一契约源
外部契约：   OpenAPI/AsyncAPI 为 proto 的生成发布物，JSON 编码
前端生成：   proto → OpenAPI → TypeScript client
Java：       不作为主语言，只允许局部例外
流处理：     一期采用 Go 自研批量流式管线，不默认引入 Flink
内部编码：   CanonicalBatch + Protobuf（二进制）
消息主干：   Kafka
元数据库：   PostgreSQL
缓存：       Valkey
时序库：     TimescaleDB（POC 已定版）
对象存储：   S3 API 抽象，私有化实现待许可证与运维评估
API 网关：   APISIX
用户认证：   Keycloak
可观测性：   OpenTelemetry + Prometheus + Grafana + Loki/Tempo
部署：       Kubernetes/K3s + Helm
```

## 2.2 最重要的六个判断

1. **后端主语言选 Go**：团队匹配、边缘适配强、内存占用低、部署简单，且当前负载并不要求 JVM；
2. **Java 不做对半混合**：只允许用于 OPC UA 适配器或未来 Flink 任务等局部边界组件；
3. **Flink 从默认必选降级为可选演进**：现有数据处理需求可由 Go 管线承担；
4. **内部热路径必须批量化、二进制化**：不能逐点 JSON 上 Kafka，不能逐点访问 Redis/数据库；
5. **时序库不能只看写入和压缩率**：必须验证 first-write-wins、冲突检测、per-point quality、乱序写入和许可证——POC 已实证正确性语义是唯一决定性差异（`poc/tsdb/RESULTS.md`）；
6. **Kratos + proto-first 是契约主路线**：proto 为唯一契约源，OpenAPI 是生成物而非手写源；前端 TypeScript 默认从 OpenAPI 生成，不押注实验性 proto-to-TypeScript 插件；
7. **时序库定版 TimescaleDB**：POC 实证唯一能原生保证首值不可变的候选（2026-12-09 定版，国产化切换义务同日评估后放弃，ADR-16 撤销）；接口抽象仍作为常规工程实践保留。

## 2.3 明确不建议

- 不建议自研 MQTT Broker；
- 不建议把 Go 原生 `plugin` 包作为 codec 插件机制；
- 不建议 Go/Java 对半混合开发；
- 不建议一期引入 Flink 作为基础依赖；
- 不建议内部热路径使用逐点 JSON；
- 不建议把字符串数组形式的 quality 直接作为每点高频存储格式；
- 不建议让外部消费者直连内部 Kafka 或时序库；
- 不建议用 Redis/Valkey 做持久消息队列或遥测主存储；
- 不建议把 Prometheus 当业务遥测数据库；
- 不建议把 ClickHouse 作为遥测主存储；
- 不建议手写 OpenAPI 与手写 proto 双源并行维护；
- 不建议把实验性 protoc-gen-typescript-http 作为生产主链路；
- 不建议把 Kratos 用于 Kafka 管线本体、TSDB writer 热路径或协议接入主循环。

---

# 第 3 章 前端技术选型

## 3.1 推荐组合

```text
React
TypeScript
Vite
Ant Design
TanStack Query
Zustand（默认）或 Redux Toolkit（复杂状态场景）
ECharts
TypeScript Client 由 proto → OpenAPI 生成
Vitest + Playwright
```

## 3.2 选择理由

| 技术 | 理由 |
|---|---|
| React + TypeScript | 团队已明确前端使用 React；类型系统适合大型后台控制台 |
| Vite | 构建快、开发体验好、生态成熟 |
| Ant Design | 企业级后台组件完备，适合中文企业级管理界面 |
| TanStack Query | 管理服务端状态、缓存、刷新、分页和异步状态，减少样板代码 |
| Zustand | 本地 UI 状态轻量；如果跨模块状态复杂，可用 Redux Toolkit |
| ECharts | 时序曲线、质量统计、通道状态、设备分布等图表能力成熟 |
| OpenAPI TS Client | proto → OpenAPI → TS 生成链与后端 proto-first 对齐，避免手写 DTO 漂移 |

## 3.3 前端边界

前端控制台负责：

- 租户/命名空间/产品/设备/通道管理；
- 凭证、应用、订阅配置；
- 命令与 OTA 状态查看；
- 质量统计、缺口、死信、重放任务；
- 文件/波形元数据查询；
- 审计与用量视图。

不建议在 React 控制台中完整重实现 Grafana 的运维监控能力：

```text
平台业务管理视图  → React Console
平台运行监控视图  → Grafana
```

---

# 第 4 章 后端主语言评估

## 4.1 结论

> **后端主语言选 Go。Java 不作为主语言，只保留为局部例外。**

推荐目标：

```text
Go：占后端代码 90% 以上
Java：仅在确有必要的边界组件中出现
```

## 4.2 Go 与 Java 对比

| 维度 | Go | Java | 结论 |
|---|---|---|---|
| 团队效率 | 团队主语言 | 能做但非主力 | Go 明显占优 |
| MQTT/TCP/UDP/HTTP 接入 | goroutine 适合高并发 IO，部署轻 | Netty 也成熟 | Go 略优 |
| 边缘 Agent | 静态二进制、低内存、交叉编译方便 | JVM 在边缘侧重 | Go 明显占优 |
| 数据处理吞吐 | 批量化后足够 | JVM 长运行吞吐也强 | 基本打平 |
| Kafka 客户端 | franz-go 成熟 | Java 客户端最成熟 | Java 略优 |
| 复杂流处理 | 无成熟官方 Flink Go DataStream API | Flink/Kafka Streams 生态强 | Java 明显占优 |
| OPC UA 等工业协议 | Go 库可用但生态较弱 | Eclipse Milo 成熟 | Java 局部占优 |
| 管理/OHS/API 服务 | 需要工程纪律，但完全可做 | Spring 企业级生态成熟 | Java 略优 |
| 内存/镜像/启动速度 | 小、快、简单 | JVM 占用更高 | Go 占优 |
| 单语言一致性 | 中心、边缘、管线都可 Go | 边缘大概率仍需 Go | Go 占优 |

## 4.3 为什么性能不是决定因素

设计中心档的数据处理资源按 48C 估算，峰值 50 万点/秒摊薄后约 1 万点/秒/核。真正的性能风险不是 Go 或 Java 语言本身，而是以下实现方式：

- 每个点位一条 JSON Kafka 消息；
- 每个点位一次 Redis 请求；
- 每个点位一次数据库写入；
- 无界 goroutine/无界队列；
- 每个通道一个 goroutine/timer；
- 批量设备消息在物理传输层被拆成过碎消息；
- 序列化层重复传输 tenant/device/schema 等批量级字段。

只要采用批量化、Protobuf、受控 worker pool、批量写库和 Kafka 背压，Go 足够支撑当前规模。

## 4.4 什么时候应该选择 Java 为主语言

只有以下条件之一成立，才建议重新评估 Java 作为主语言：

1. 架构明确要求以 Flink DataStream 作为核心流处理运行时；
2. 大量中心侧 OPC UA/工业协议适配必须依赖 Java 成熟生态；
3. 团队实际 Java 能力显著强于 Go；
4. 未来平台的主要工作负载从设备遥测管线转变成复杂事件流关联分析。

当前这些条件均不成立。

## 4.5 Java 的允许例外

允许局部使用 Java 的场景：

```text
OPC UA 适配器：如果 Go OPC UA 库经验证不满足要求，可用 Eclipse Milo 编写独立适配器
Flink 任务：如果未来确实引入 Flink，Java/Scala 只用于该计算任务
```

要求：

- Java 组件必须通过版本化契约与平台交互；
- 不允许 Java/Go 两边重复维护核心领域模型；
- Java 组件数量应控制在极少数，不形成第二套平台技术体系。

---

# 第 5 章 总体技术栈

## 5.1 推荐栈总表

| 层 | 推荐技术 | 备注 |
|---|---|---|
| 前端 | React + TypeScript + Vite + Ant Design | 管理控制台 |
| 后端主语言 | Go | 接入、管线、OHS、控制面、边缘 |
| API 契约 | proto-first（Buf 管理）；OpenAPI/AsyncAPI 为生成发布物 | 单一契约源 |
| 内部事件编码 | Protobuf + Buf | 热路径二进制编码 |
| 服务框架 | Kratos v3 | 控制面/OHS/订阅管理；不用于数据热路径 |
| 内部 RPC | gRPC（Kratos 生成绑定） | HTTP/gRPC 双协议共用同一 proto |
| MQTT Broker | EMQX 商业版优先；VerneMQ 备选 | 许可证是前置决策 |
| TCP/UDP/私有协议 | Go 自研协议适配器 | 不在 Broker 内做业务解析 |
| 消息流 | Kafka 4.x KRaft | 内部数据主干 |
| 数据处理 | Go 自研管线 + Kafka consumer groups | Flink 可选演进 |
| 插件沙箱 | WASM/wazero 或进程级插件 | 不用 Go native plugin |
| 元数据库 | PostgreSQL | 租户、设备、命令、审计、outbox |
| Go DB 访问 | pgx/v5 + sqlc | 热路径避免 GORM |
| 缓存 | Valkey | 最新值、会话、限流、热点元数据 |
| 时序库 | TDengine / IoTDB / TimescaleDB POC | 不能只看写入性能 |
| 对象存储 | S3 兼容存储 | 私有化实现需许可证与运维评估 |
| 分析库 | ClickHouse（可选） | 只做下游分析副本 |
| API 网关 | APISIX | TLS、路由、粗粒度限流 |
| 用户身份 | Keycloak | OIDC/SAML/LDAP |
| 日志/指标/追踪 | OpenTelemetry + Prometheus + Grafana + Loki/Tempo | 统一可观测性 |
| 部署 | Kubernetes/K3s + Helm | Docker Compose 仅开发环境 |
| CI/CD | GitLab CI/GitHub Actions | 契约检查、许可证扫描、镜像扫描 |

## 5.2 逻辑部署单元

初期不建议微服务化过细，推荐物理部署单元：

```text
iot-access       接入与协议适配
iot-pipeline     标准化、校验、质量、路由
iot-data         时序写入、查询、订阅、文件
iot-core         租户、设备、命令、应用、权限
iot-console      React 管理控制台
```

逻辑模块仍可保持清晰拆分：

```text
iot-api                  契约定义
iot-access-gateway       接入端点/会话
iot-protocol-runtime     codec 运行环境
iot-ingestion-service    数据管线
iot-quality-service      静默/缺口/漂移/统计
iot-data-service         写入与查询
iot-subscription-service 订阅分发
iot-command-service      命令控制
iot-file-service         文件/波形
iot-export-service       导出
iot-tenant-service       租户/命名空间/配额
iot-auth-service         认证授权
iot-edge-service         边缘管理
```

---

# 第 6 章 Go 工程栈建议

## 6.1 服务框架：Kratos

推荐：

```text
Kratos v3 + proto-first
同一 proto 生成 gRPC 绑定、HTTP transcoding 绑定与 OpenAPI
```

### 采用理由

- 与 Go 主语言和 Protobuf 契约体系天然一致；
- 一套 service 实现同时暴露 HTTP JSON 与 gRPC；
- HTTP 路由通过 `google.api.http` 注解声明，OpenAPI 从同一 proto 生成；
- middleware 体系统一承载认证、校验、追踪、审计、限流等横切能力；
- v3 支持流式 RPC：server-streaming 映射 SSE，client/bidirectional streaming 映射 WebSocket，与订阅服务匹配；
- 官方 layout 的 server/service/biz/data 分层与平台架构方向一致；
- MIT 许可证，商业化交付无许可证障碍。

### 使用边界

Kratos 定位为**服务传输与工程框架**，不是平台架构本身：

```text
适合：OHS、设备/产品/通道管理、命令、订阅管理、查询 API、内部 gRPC
不适合：Kafka 管线本体、TSDB writer 热路径、TCP/UDP 协议接入主循环、
        边缘采集、codec 高频解析内核
```

数据平面服务可以复用 Kratos 的 lifecycle/config/logging 等基础设施，但不要把数据热路径硬塞进 request/response 框架。

约束：

- `biz/domain` 不依赖 Kratos 类型；
- `data/repository` 不依赖 Kratos 类型；
- Kratos 只出现在 server/service/transport/middleware 层；
- layout 是参考模板而非强制：数据访问仍使用 pgx/sqlc，不照搬模板中的 Ent 示例；
- Wire 依赖注入可选，小服务可手写 constructor injection。

### 错误模型适配

Kratos 默认错误结构 `{code(HTTP status), reason, message, metadata}` 与平台统一错误契约 `{code(字符串业务码), message, details, traceId}` 不一致，必须通过 custom error encoder 适配：

```text
Kratos HTTP status → HTTP 状态码
Kratos reason      → 平台业务错误码
metadata           → details
trace middleware   → traceId
```

错误码枚举定义在 proto（`error_reason.proto`）中，通过 protoc-gen-go-errors 生成类型安全 helper。该适配是 POC 首要验证项。

### 校验

推荐 protovalidate（反射校验，无需额外代码生成）：

```text
proto/protovalidate：结构校验——必填、长度、范围、格式
biz 层：跨字段规则、状态机、权限、租户约束、业务一致性
```

### 版本风险

Kratos v3 是 2026 年发布的新大版本，streaming、buf v2 工具链等能力较新，生产验证时间有限：

- 不回头选 v2，但 v3 采用前必须完成骨架 POC；
- 锁定版本，升级跟随回归测试；
- 保持分层边界，使框架替换成本可控。

### 中间件划分

Kratos middleware 适合：recovery、logging、tracing、metrics、validation、authn、租户上下文解析、request id/trace id、粗粒度限流。

以下内容不要只放中间件：租户资源归属判断、namespace scope、设备/通道级权限、命令状态机、幂等语义、配额扣减——这些在 biz/service 层显式实现。

## 6.2 PostgreSQL 访问

推荐：

```text
pgx/v5 + pgxpool
sqlc 生成类型安全查询
goose 管理 schema migration
```

原则：

- 热路径不使用 GORM；
- SQL 显式可见，不依赖 ORM 隐式查询；
- 事务边界显式；
- 命令/状态机使用 PostgreSQL 事务和乐观锁；
- 所有查询带 context timeout；
- migration 在部署流水线执行，不依赖多副本启动时自动迁移。

## 6.3 Kafka 客户端

推荐：

```text
franz-go
```

理由：

- 纯 Go；
- 支持新版 Kafka 协议；
- 性能较好；
- 支持事务、幂等 producer、消费者组、压缩、管理操作。

使用约束：

- 不依赖 Kafka EOS 来解决业务端到端幂等；
- 写外部存储时仍必须采用幂等写入与位点控制；
- 消费位点只有在处理结果安全持久化后才能推进。

## 6.4 缓存

推荐：

```text
Valkey + go-redis 客户端
```

用途：

- 最新值缓存；
- 设备在线状态；
- 会话上下文；
- 热点元数据；
- 限流计数；
- 短窗口去重辅助。

禁止：

- 作为遥测主存储；
- 作为唯一持久队列；
- 存储不可恢复的唯一业务状态。

## 6.5 对象存储客户端

推荐：

```text
AWS SDK for Go v2 + S3-compatible endpoint
```

要求：

- 业务代码只依赖内部 FileService/ObjectStore 抽象；
- 不直接散布 MinIO/OSS/S3 的厂商特定 API；
- 支持签名 URL、分块上传、生命周期策略、checksum 校验。

## 6.6 日志、指标与追踪

推荐：

```text
log/slog 或 zap
OpenTelemetry Go
Prometheus client_golang
```

原则：

- 热路径避免每点日志；
- trace 采样率可配；
- 异常数据 100% 采样；
- metrics 不使用 deviceId 作为 label；
- 结构化日志必须携带 tenantId、deviceId、traceId、messageId 等上下文字段。

---

# 第 7 章 数据契约与序列化选型

## 7.1 proto-first：proto 为唯一契约源

平台采用 proto-first 契约体系：

```text
proto 是契约源（source of truth）
OpenAPI 是从 proto 生成的对外发布物
TypeScript client 是从 OpenAPI 生成的前端消费物
AsyncAPI/事件文档是事件契约的治理层
```

禁止：

```text
手写 OpenAPI + 手写 proto 双源并行维护
```

双源几乎必然漂移。如果未来放弃 Kratos/proto-first，回退方案是 OpenAPI YAML 为唯一源 + oapi-codegen，同样必须单一来源。

物理编码原则：

- 文档中的 JSON 信封是**逻辑契约表达**，不是必须直接作为 Kafka 热路径编码；
- 浏览器与外部 HTTP 消费者使用 protobuf canonical JSON；
- 内部热路径使用二进制 Protobuf；
- 外部订阅可使用 JSON，也可为高频消费者提供 Protobuf/CBOR 等高效编码；
- 契约字段语义保持一致，物理编码可以不同。

### 内外契约分离

即使都是 proto，内部模型也不能直接暴露给外部消费者：

```text
api/openapi/v1/    对外 OHS 契约（google.api.http 注解）
api/internal/      内部服务契约
api/telemetry/v1/  CanonicalBatch 数据契约
api/events/v1/     平台事件契约
```

原则：

- `openapi/v1` 只包含愿意长期对外承诺的字段与语义；
- `internal/*` 可含实现细节，但不得被外部契约引用；
- telemetry/events 是数据契约，不自动等于 OpenAPI DTO；
- `partitionKey`、`storageShard`、`retryCount` 等实现细节不得出现在 `openapi/v1`。

## 7.2 为什么内部热路径必须批量化

按总体设计中 JSON 示例估算，即使是紧凑 JSON，单点信封也可能达到约 500 字节量级。若每个点位一条消息：

- Kafka record 数暴涨；
- 序列化/反序列化 CPU 增加；
- 网络与磁盘放大；
- 压缩效果变差；
- 消费端处理次数增加。

正确方式：

```text
逻辑模型：点级 CanonicalPoint
物理传输：批级 CanonicalBatch
```

批量级字段只传一次：

```text
batchId
tenantId
namespace
deviceId
gatewayId
productKey
schemaVersion
codecVersion
ingestTime
traceId
rawPayloadRef
```

点级字段只保留点级差异：

```text
channelIndex/channelKey
eventTime
value
sequenceNo
qualityMask
```

## 7.3 Protobuf + Buf

推荐：

```text
Protobuf 作为内部 schema 源
Buf 管理生成、lint、breaking-change 检查
```

要求：

- schema 变更必须有兼容策略；
- 不允许复用字段编号；
- 不允许修改字段类型；
- 新字段必须可选；
- envelopeVersion/schemaVersion 独立演进；
- Protobuf 生成代码不入手写业务逻辑。

## 7.4 quality 编码

不建议在高频热路径直接存储/传输字符串数组：

```json
["OUT_OF_ORDER", "RETRANSMITTED"]
```

推荐内部使用：

```text
qualityMask uint32/uint64
qualityDetailRef 可选
```

规则：

- 每种质量码对应一个 bit；
- `VALID` 可使用 0 或独立 bit，需统一定义；
- 外部 API 将 mask 翻译为字符串数组；
- 异常详情进入质量事件或详情表；
- 聚合结果传播 validRatio/pointCount。

## 7.5 生成链与 CI 治理

目标生成链：

```text
proto
 ├─ protoc-gen-go              → Go message types
 ├─ protoc-gen-go-grpc         → Go gRPC server/client
 ├─ protoc-gen-go-http         → Kratos HTTP server/client
 ├─ protoc-gen-go-errors       → Go error helpers
 ├─ protoc-gen-openapi         → openapi.yaml
 └─ openapi ts generator       → 前端 TypeScript client
```

CI 必须执行：

```text
buf format --diff --exit-code
buf lint
buf breaking
buf generate + 生成物无 diff 检查
openapi.yaml lint（Spectral/Vacuum）
契约测试
```

注意：`buf breaking` 只能检查 proto 兼容性，不能覆盖 HTTP path/method 语义兼容。HTTP 路径、方法、错误结构、分页语义需要 OpenAPI diff 与契约测试兜底。

HTTP 层版本规则：

- 对外包路径 `iot.openapi.v1`，HTTP 路径前缀 `/openapi/v1`；
- HTTP 路径一旦发布不得变更，破坏性变更开新包版本；
- 生成的 `openapi.yaml` 入库并随版本发布，但**不要手工修改**，只能通过修改 proto 重新生成。

## 7.6 Protobuf canonical JSON 的前端语义

浏览器消费的是 protobuf canonical JSON，必须提前约定：

| proto 类型 | JSON 表现 | 约定 |
|---|---|---|
| int64/uint64 | 字符串 | 避免 JS 精度问题；前端按 string 处理 |
| bytes | base64 字符串 | 大对象不得内联，走对象存储 |
| Timestamp | RFC3339 字符串 | 与现有契约一致 |
| enum | 枚举名字符串 | 前端必须容忍未知枚举值 |
| 默认标量值 | 可能省略 | 区分"未设置"与"零值"时使用 optional/包装类型 |
| map | object | 不依赖顺序 |

公共 API 设计约束：

- ID 一律 string；
- 时间一律 `google.protobuf.Timestamp`；
- 慎用 `oneof`（OpenAPI 生成表达不完整）；
- 复杂过滤查询用 POST body，不在 query string 中嵌套深层结构；
- PATCH 使用 `google.protobuf.FieldMask`；
- 文件上传/下载走对象存储签名 URL，不用 multipart 过 proto。

## 7.7 前端 TypeScript 生成路径

推荐主路径：

```text
proto → openapi.yaml → TypeScript client
```

工具选择：

```text
openapi-typescript + openapi-fetch    轻量类型安全
Orval + TanStack Query                需要生成 query hooks 时
```

理由：

- OpenAPI 本来就是必须发布的对外契约；
- TypeScript 工具链成熟；
- 第三方消费者与前端共享同一份 OpenAPI。

`go-kratos/protoc-gen-typescript-http` 可一步从 proto 生成 TS client，但目前是实验性项目、采用度低：

```text
可以 POC，不作为生产主链路
```

Connect-RPC 不做默认选择：其浏览器 RPC 体验更好，但平台需要面向异构外部消费者的 REST/OpenAPI 契约，Kratos 的 google.api.http + OpenAPI 路线更匹配。

## 7.8 流式接口

Kratos v3 HTTP streaming 映射：

| Protobuf RPC | HTTP 传输 |
|---|---|
| unary | 普通 HTTP |
| server streaming | SSE |
| client streaming | WebSocket |
| bidirectional streaming | WebSocket |

适用规划：

```text
stream TelemetryPoints       → server streaming / SSE
stream PlatformEvents        → server streaming / SSE
交互式命令通道               → 可选 WebSocket
补数/大批量拉取              → 普通 unary 游标拉取（不用流）
```

必须 POC 验证：

- APISIX/Ingress 对 SSE/WebSocket 的转发与超时配置；
- 长连接数、断线重连、慢消费者背压、内存占用；
- cursor 断点恢复与订阅分发语义的结合；
- 该能力在 v3 中较新，需验证生产稳定性。

## 7.9 proto-first 不适配的场景

以下场景不强行 proto 化：

```text
设备原始协议报文      二进制/私有协议，由 codec 转换
文件/波形本体         对象存储 + 签名 URL，proto 只描述元数据
webhook 出站投递      proto 可定义消息 schema，投递语义由 AsyncAPI/订阅契约治理
外部事件订阅文档      需要 AsyncAPI 或等价治理层，proto 文件本身不是面向外部消费者的事件治理格式
```

OpenAPI 生成不是无损转换，`oneof`/复杂 query/多态请求体等场景表达受限——公共契约设计时主动规避，而不是事后修补生成物。

---

# 第 8 章 接入层选型

## 8.1 MQTT Broker

推荐优先级：

```text
首选：EMQX 商业版
备选：VerneMQ 经过 POC 后使用
边缘/单节点：Mosquitto 或 NanoMQ
禁止：自研 MQTT Broker
```

### EMQX

优点：

- 国内物联网场景成熟；
- 集群、运维、文档和商业支持完善；
- 适合 20 万级连接设计容量。

限制：

- EMQX 5.9+ 已转向 BSL 1.1；
- 集群生产部署和托管/嵌入式商业交付需要确认许可证；
- 不能默认认为可以免费商用集群。

### VerneMQ

优点：

- Apache 2.0 源码许可；
- 支持 MQTT 3.1/3.1.1/5.0；
- 支持集群。

风险：

- 生态、工具链、商业支持和国内案例不如 EMQX；
- 官方二进制分发与支持模式需要单独确认；
- 必须做连接数、重连风暴、QoS、会话恢复和故障切换 POC。

### Mosquitto/NanoMQ

适合：

- 边缘节点；
- 单点低规模场景；
- 协议桥接。

不建议：

- 作为中心生产级集群 Broker。

## 8.2 HTTP 接入

推荐：

```text
APISIX/Kubernetes Ingress + Go HTTP ingest service
```

用途：

- 低频设备上报；
- 补数接口；
- 文件元数据上传；
- 边缘网关控制面通信。

## 8.3 TCP/UDP/私有协议

推荐：

```text
Go Protocol Adapter
```

职责：

- 长连接管理；
- 帧边界识别；
- 基础认证；
- 原始报文接收；
- 发布 RawBatch 到 Kafka。

禁止：

- 在协议适配器内直接写时序库；
- 在适配器内实现业务语义；
- 无界 goroutine/无界缓存。

## 8.4 OPC UA/Modbus

建议：

- Modbus/串口优先放边缘侧；
- OPC UA 优先评估 Go 库是否满足协议、认证和订阅要求；
- 若不满足，可用 Java/Eclipse Milo 编写独立 OPC UA 适配器；
- 该适配器只输出平台标准契约，不影响后端主语言决策。

---

# 第 9 章 消息流与数据处理选型

## 9.1 Kafka

推荐：

```text
Kafka 4.x KRaft
```

用途：

- 接入与处理解耦；
- 削峰填谷；
- 重放；
- 订阅分发缓冲；
- 死信与质量事件通道。

> **修订（ADR-0003）**：遥测主管线采用进程内管线 + 单输出 topic；`iot.raw.v1`/`iot.decoded.v1` 不再创建。下面是当前有效 topic：

```text
iot.normalized.v1
iot.quarantine.v1
iot.device-event.v1
iot.command-event.v1
iot.quality-event.v1
iot.management-outbox.v1
```

分区原则：

- key 使用 `tenantId + deviceId` 或 `deviceId`；
- 保证同设备近似有序；
- 不默认按租户/设备创建 topic；
- 高敏感或超大型租户可作为强化隔离例外。

## 9.2 不默认引入 Flink

总体方案选择的是：

```text
至少一次 + 幂等
不追求伪 exactly-once
```

现有数据质量处理大多是：

- 小 keyed state；
- 滑动窗口近似去重；
- sequence/eventTime 比较；
- 分钟级静默扫描；
- 漂移统计；
- 批处理重放。

这些能力可以通过 Go 管线实现，不需要默认承担 Flink 集群和 Java 技术栈成本。

## 9.3 推荐 Go 管线结构

```text
MQTT/EMQX message
   ↓
iot-access 进程内管线
   ├─ decode              协议解码
   ├─ normalize           标准化/schema校验/时间处理
   └─ quality             去重/乱序/补传/质量码
   ↓
Kafka iot.normalized.v1
   ├─ iot-tsdb-writer       批量写入时序库
   ├─ iot-latest-writer     最新值/在线状态缓存
   ├─ iot-subscription      订阅分发
   ├─ iot-quality-stats     质量统计
   └─ iot-archive-writer    冷归档/分析副本
```

## 9.4 在线与离线共用处理逻辑

必须把以下逻辑实现为可复用的 Go library，而不是散落在 consumer 中：

```text
decode adapter output normalization
schema validation
time validation
quality assessment
dedupe/order evaluation
canonical batch construction
```

然后：

- 在线 Kafka consumer 调用同一套逻辑；
- 死信重放调用同一套逻辑；
- 原始报文重解析调用同一套逻辑；
- 单测/契约测试直接调用同一套逻辑。

## 9.5 状态实现策略

| 状态 | 推荐实现 | 正确性兜底 |
|---|---|---|
| 去重窗口 | 本地 LRU/bloom + Valkey 辅助 | 存储层幂等/冲突处理 |
| 最近 sequenceNo | 分区内存 + 定期持久化 | 可从最新状态/存储重建 |
| 最近 eventTime | 最新值缓存 | 可重建，丢失只影响标记准确性 |
| 静默状态机 | PostgreSQL/Valkey + 分片扫描 | 持久化事件和状态表 |
| 漂移窗口 | 每设备小 ring buffer | 丢失只影响短期统计 |
| 缺口状态 | PostgreSQL | 持久化，可查询、可关闭 |

原则：

> 内存状态用于提升效率和实时性，正确性最终由持久化状态、幂等写入、事件和重放机制保证。

## 9.6 Goka 的位置

Goka 可作为 keyed state 的评估选项，但不应默认作为核心依赖。

原因：

- 它比手工管理 Kafka consumer state 更结构化；
- 但它不是 Flink 的完整替代品；
- event-time/window/timer 生态和能力仍有限；
- 引入前必须用真实质量场景 POC。

## 9.7 何时重新评估 Flink

出现以下情况时，可重新评估 Flink：

- 复杂 event-time window join；
- 多流关联分析；
- 大规模 keyed state 且不能靠存储幂等兜底；
- 频繁变更的通用流式规则/SQL；
- 团队明确愿意长期维护 Java/Flink 技术栈。

引入方式也应该是局部计算任务，而不是把整个平台切换为 Java。

---

# 第 10 章 插件体系选型

## 10.1 不使用 Go native plugin

不推荐把 Go 原生 `plugin` 包作为 codec 插件机制，原因：

- 平台/操作系统限制明显；
- 卸载能力弱；
- 构建版本强耦合；
- 隔离不足；
- 插件异常可能影响宿主；
- 不适合多租户和第三方插件。

## 10.2 推荐两级插件体系

### A. 内置高频 codec

适用：

- 平台核心设备协议；
- 高吞吐协议；
- 平台自己长期维护的 codec。

实现：

```text
Go interface + 编译期注册
```

优点：

- 性能最高；
- 调试方便；
- 部署简单。

### B. 沙箱 codec

适用：

- 第三方插件；
- 厂商定制插件；
- 低频但需要隔离的协议；
- 需要热加载和严格资源限制的插件。

优先推荐：

```text
WASM + wazero
```

插件输入输出使用 Protobuf：

```text
DecodeRequest(payload, deviceContext, config) -> CanonicalBatch
EncodeRequest(command, deviceContext, config) -> DevicePayload
```

能力要求：

- 禁止网络访问；
- 禁止文件系统访问；
- 禁止直接访问数据库；
- 限制内存、CPU/指令执行时间；
- 版本化 artifact；
- 支持灰度和回滚。

备选：

```text
进程级插件 + gRPC/stdin-stdout
```

进程级插件隔离更强，但调用开销更高，适合低频高隔离场景。

## 10.3 插件治理

必须具备：

- 插件 ID + 版本；
- productKey 与 codecVersion 绑定；
- 插件测试工具；
- 解析成功率指标；
- 灰度发布；
- 回滚机制；
- 原始报文重解析能力。

---

# 第 11 章 存储选型

## 11.1 元数据与控制面：PostgreSQL

推荐：

```text
PostgreSQL
```

承载：

- Tenant/Namespace；
- Product/Device/Channel；
- Application/ApiClient；
- Subscription；
- Schema 版本；
- Command/CommandExecution；
- AuditLog；
- Outbox；
- ExportTask；
- 配额与计量。

要求：

- 所有租户数据带 `tenant_id`；
- 权限判断以应用层为主，RLS 只能作为补充；
- 命令、导出、OTA 等状态机显式落库；
- outbox 保证管理事件可靠发布；
- Flyway/Liquibase 等价物在 Go 栈中使用 goose/golang-migrate。

### 与 TimescaleDB 的实例边界

PostgreSQL 元数据库与 TimescaleDB 时序库必须部署为两个独立实例/集群，开发环境也不例外。两者共享 PostgreSQL 运维生态不代表可以合用实例：业务元数据只写 PostgreSQL，遥测点值只写 TimescaleDB，以保证故障域、容量规划、备份保留策略和升级节奏彼此独立。

## 11.2 时序库：候选与决策框架

### 候选对比

| 候选 | 优势 | 主要风险 | 建议定位 |
|---|---|---|---|
| TDengine | 物联网场景贴合，写入、压缩、降采样、分层能力强，有国产案例 | AGPLv3/商业授权；重复 timestamp 覆盖语义；per-point quality 和冲突处理需验证 | 技术强候选，许可证与写入语义是门槛 |
| Apache IoTDB | Apache 2.0，物联网模型贴合，Go client，压缩能力好 | 同样存在重复 timestamp 覆盖语义；多租户隔离和运维需验证 | 许可证友好强候选 |
| TimescaleDB | PostgreSQL 生态，唯一约束/ON CONFLICT 能力强，工程可控性好 | 压缩和极致写入可能不如专用 TSDB；Community/TSL 功能许可需确认 | 正确性和运维简单性强的候选 |
| ClickHouse | append-only、分析和压缩能力强 | 点查询高并发、删除/租户退出、查询时去重复杂 | 下游分析副本，不建议主时序库 |

### 关键问题：裸 upsert 不等于冲突检测

总体设计要求：

```text
同键同值 → 幂等无操作
同键不同值 → CONFLICT 事件 + 双值留存
原始数据不可变
```

但 TDengine/IoTDB 的常见行为是相同 series/timestamp 后写覆盖先写。覆盖型 upsert 可以支持幂等重试，但不能自动满足：

- first-write-wins；
- 同键不同值识别；
- 原始值不被覆盖；
- 冲突双值留存。

因此时序库 POC 必须验证以下至少一种实现路径：

1. 数据库唯一约束 + 条件写入（TimescaleDB 更有优势）；
2. 复合主键/版本共存 + 查询侧去重；
3. 写入前冲突检测 + 冲突旁路表；
4. append-only 事实流 + 时序库作为物化视图。

在该问题没有明确方案前，不应把任何覆盖型 TSDB 定为最终选择。

### POC 验证结论与定版（2026-12-09）

完整证据链见 `poc/tsdb/RESULTS.md`。关键实证：

| 验证项 | TimescaleDB 2.32 | TDengine 3.4 | IoTDB 2.0 |
|---|---|---|---|
| 同键异值重写（朴素路径） | 唯一约束报错，先写值保留 | **静默覆盖，先写值丢失** | **静默覆盖，先写值丢失** |
| 首值不可变实现 | 原生 `ON CONFLICT DO NOTHING`，原子无竞态（压缩后仍有效，已实证） | 仅应用侧读前检测，有竞态 | 同左，且成本达写入的 9.5 倍 |
| 数据库级 FWW 开关 | 不需要 | **不存在（UPDATE 选项已在 3.x 移除）** | 不存在 |
| 压缩后存储（bytes/点） | 8.6 | 10.3 | 6.8 |
| 写入吞吐（单机） | 10~24 万点/秒（FWW~朴素） | ~30 万点/秒 | ~97 万点/秒（memtable 行为） |

定版（已由 11.7 的撤销决策取代以下历史约束）：

```text
主选/当前定版：TimescaleDB
许可证驱动替代候选：IoTDB
不推荐：TDengine 作为主动选择
```

原“国产化可切换性是强制架构要求、必须保留 TDengine adapter”的判断已撤销。
11.7 中 adapter/TSAL 内容仅作为 POC 前历史分析保留，不再构成当前架构义务；
正确性仍不得依赖单厂商私有行为，但不需要为国产化切换维护 TDengine adapter。

性能与存储效率实证均不构成区分项（三库同量级）；TDengine/IoTDB 的
覆盖语义决定了它们只能配合"管线唯一防线"架构使用。

## 11.3 per-point quality 存储

推荐：

```text
qualityMask BIGINT/INTEGER
qualityDetailRef 可选
validRatio/pointCount 用于聚合
```

不建议：

- 每点存储 JSON 字符串数组；
- 每个质量码独立布尔列；
- 把质量详情直接平铺到所有点。

POC 必须实测：

- qualityMask 对压缩率的影响；
- 按 quality 过滤的查询性能；
- 聚合时 validRatio 计算成本；
- 异常详情的旁路存储成本。

## 11.4 对象存储

推荐原则：

```text
统一 S3 API 抽象
业务代码不直接绑定具体厂商
```

可选实现：

| 场景 | 建议 |
|---|---|
| 公有云/专有云 | 云 OSS/S3 |
| 私有化已有存储 | 客户既有对象存储/分布式存储 |
| 私有化新建、开源优先 | POC SeaweedFS 或 Ceph |
| 商业支持优先 | 商业对象存储或 MinIO 商业方案 |

MinIO 不应再作为无条件默认选项，需要许可证、维护模式、商业支持和运维能力评估。

## 11.5 缓存：Valkey

推荐：

```text
Valkey
```

理由：

- Redis 协议兼容；
- BSD 许可证清晰；
- 满足最新值、会话、热点缓存、限流等需求。

## 11.6 分析存储：ClickHouse（可选）

适合：

- 跨租户/跨设备统计分析；
- 质量统计报表；
- 大数据量聚合查询；
- 运营分析副本。

不适合：

- 遥测主存储；
- 强一致当前值存储；
- 高频点查询唯一入口；
- 承载租户退出和频繁删除的主存储。

## 11.7 时序库可替换性架构（国产化切换保证）

> **⚠️ 本节已于 2026-12-09 撤销**：决策层评估后不再承接国产化切换义务，TimescaleDB 直接定版，无需维护 TDengine adapter 与双引擎 CI。本节保留存档价值——若政策风险重估，本节仍是完整的应对预案。其中"接口抽象、引擎特性隔离"作为常规工程实践依然推荐执行，但不再作为强制义务。

### 政策约束

国家信创政策与集团国产化要求：时序数据库必须保留切换至国产数据库的
能力。候选池中的国产时序库为 TDengine（涛思数据）。IoTDB 是否计入国产
化口径（清华大学主导、天谋科技商业化、Apache 2.0）需按集团政策认定
标准确认——该认定直接影响备选池大小，见第 20 章待确认输入。

### 核心架构立场：正确性必须数据库无关

POC 已实证（`poc/tsdb/RESULTS.md`）：三个候选库的写入正确性语义存在
本质差异，且覆盖型语义是硬编码行为（TDengine 甚至在 3.x 移除了 2.x
的 UPDATE 控制项——厂商有过变更核心语义的先例）。

可切换性要求的逻辑推论：

> **架构在任何时刻都必须能在语义最弱的引擎上正确运行。
> 因此正确性不得依赖任何特定数据库的存储层能力。**

各防线在可切换架构下的重新定位：

| 机制 | 原定位 | 可切换架构下的定位 |
|---|---|---|
| 管线内去重（messageId 幂等键+去重状态） | 第一道防线 | **法定第一道防线：必须完备，非 best-effort** |
| 管线冲突检测+冲突旁路表 | 配套机制 | **法定唯一防线** |
| 原始报文归档（对象存储，不可变） | 纠错/重解析手段 | **数据正确性最终保障 + 数据库迁移通道** |
| 存储层键保护（Timescale 唯一约束） | 存储层兜底 | **机会性增强：存在则用，架构不依赖** |

注意：这不等于放弃 Timescale 的键保护——运行时仍应使用
`ON CONFLICT DO NOTHING`（成本已实测可接受），只是架构正确性
不允许建立在其之上。

### TSAL（时序抽象层）设计原则

1. **接口语义按最低公约数设计**：TSAL 写入语义声明为"引擎不保证
   同键幂等与键保护，同键重写的处置行为视为未定义"。写入方（管线）
   必须在写入前完成全部去重与冲突检测——这正是管线唯一防线的
   接口化表达。
2. **批量优先的接口形状**：WriteBatch（按序列归组的 canonical 点批）、
   QueryRange / QueryLatest / QueryAggregate。引擎特有类型、SQL 方言、
   连接细节不外泄到接口之外。
3. **引擎特性隔离**：Timescale 压缩策略、continuous aggregates、
   hyperfunctions，TDengine 的 interval/partition 语法等，只能作为
   **可重建派生物**使用（如降采样表——其内容可随时在新引擎重建），
   不得成为写入/查询正确性的逻辑依赖。
4. **查询语义化**：对外查询 API 按语义定义（设备/通道/时间范围/聚合
   粒度），每引擎一个 translator。引擎间聚合能力不齐时，差额在应用层
   补齐，不向消费者暴露引擎差异。
5. **schema 中立的数据模型**：series key（deviceId+channelId）、
   qualityMask、双时间在两类引擎模型（行存宽表/一序列一表）间都可
   映射，映射规则集中在 adapter 内部。

### "保证可切换"的唯一真实含义：持续验证

可切换性不是设计承诺，是测试纪律：

1. **契约测试套件**：POC harness（T1~T10 语义实验，`poc/tsdb/harness`）
   进化为 CI 契约测试；任何 adapter（含未来新增引擎）必须通过同一套件；
2. **双引擎 CI**：摄入链路端到端测试至少在 TimescaleDB 与 TDengine
   两个 adapter 上定期执行（允许 nightly，不要求每提交）；
3. **TDengine adapter 持续维护**：即使生产主用 TimescaleDB，TDengine
   adapter 必须随主干同步演进。**不持续维护的"可切换"会在一年内
   退化为谎言**——这是国产化义务的实际成本，必须在排期中立账。

### 迁移预案（切换 runbook 骨架）

触发条件：政策或商务要求切换。路径：

1. 目标引擎部署就绪，adapter 通过契约测试套件；
2. **双写期**：管线 fan-out 双写两引擎（TSAL 支持 multi-writer 配置）；
3. **历史回填**：从原始报文归档重放迁移窗口内数据（要求归档保留期
   覆盖迁移窗口，或辅以 TSDB→TSDB 导出工具）；
4. **一致性校验**：按序列比对行数与抽样哈希，出具校验报告；
5. **读切换**：查询层切至新引擎，旧引擎只读保留一个观察期后退役。

诚实的成本说明：切换永远不是免费的。该架构保证的是"成本有界、
经过演练"——数据迁移本身仍是真实项目，但架构确保它只是迁移项目，
而不是重写项目。

### 必须诚实记录的代价

- 最低公约数设计放弃部分引擎特定优化（或将其隔离为可重建派生物）；
- 双引擎 CI 与 adapter 双维护是持续性人力成本；
- 管线去重窗口之外的迟来冲突，在覆盖语义引擎上会静默丢失先写值——
  这是可切换架构主动接受的残余风险，由归档重放与异步冲突扫描补偿；
- 若国产化时限紧迫（如一年内强制），应重新评估"直接以 TDengine
  起步"是否比"Timescale 起步+迁移"总成本更低——见第 20 章待确认输入。

---

# 第 12 章 开放接口、安全与身份选型

## 12.1 API 网关

推荐：

```text
Apache APISIX
```

职责：

- TLS 终止；
- 路由；
- 粗粒度限流；
- WAF/网关层安全策略；
- 基础认证集成。

边界：

```text
APISIX 不负责细粒度业务授权
OHS 服务负责租户、命名空间、资源、订阅范围、配额、审计和契约转换
```

## 12.2 OHS 服务

推荐：

```text
Go + Kratos v3 + proto-first
```

原因：

- 查询/订阅服务并发高，Go 内存效率好；
- proto 生成 HTTP/gRPC 双协议绑定，类型安全保障边界稳定；
- server-streaming 原生映射 SSE，与订阅分发匹配；
- middleware 统一承载认证、审计、配额、追踪；
- 与后端主语言和服务框架一致，降低维护成本。

约束：

- OHS 契约独立维护在 `openapi/v1` proto 包，不直接复用内部 telemetry/internal 契约；
- 细粒度授权、配额扣减、幂等判断在 biz 层显式实现，不只依赖网关或中间件；
- 文件/波形本体走签名 URL，OHS 只处理元数据。

## 12.3 用户认证

推荐：

```text
Keycloak
```

用于：

- 平台运营用户；
- 租户管理员；
- OIDC/SAML/LDAP 集成；
- 控制台登录。

不用于：

- 每台设备一个 Keycloak client；
- 替代平台设备凭证体系；
- 替代平台内部细粒度资源授权。

## 12.4 设备与应用凭证

```text
设备认证：X.509 / Token / PSK，由平台设备凭证体系管理
应用认证：OAuth2 Client Credentials / signed token / mTLS
授权判断：平台本地 scope + tenant + namespace + resource filter
```

---

# 第 13 章 边缘侧选型

## 13.1 推荐组合

```text
Go 静态二进制
SQLite/WAL 本地队列
Paho MQTT Go client
本地配置快照
可选本地 Broker：NanoMQ/Mosquitto
```

## 13.2 边缘职责

- 南向协议采集；
- 本地缓存与断网续传；
- 波形切片与压缩；
- 特征提取预处理；
- 限速补传；
- 设备时间同步辅助；
- 远程配置和 OTA 执行。

## 13.3 边缘禁止事项

- 不计算行业指标；
- 不做行业预警；
- 不保存唯一业务事实；
- 不直接访问中心数据库；
- 不绕过中心契约直接写时序库。

---

# 第 14 章 可观测性与部署选型

## 14.1 可观测性

推荐：

```text
OpenTelemetry
Prometheus
Grafana
Loki
Tempo 或 Jaeger
Alertmanager
VictoriaMetrics（可选，长周期/高基数指标）
```

约束：

- 不使用 deviceId 作为 Prometheus label；
- 推荐维度：tenant、namespace、product、protocol、qualityStatus、codecVersion；
- 单设备细节进入日志、trace、事件和诊断接口；
- 审计日志与运行日志分离。

## 14.2 部署

推荐：

```text
Kubernetes/K3s + Helm
```

原则：

- 云环境优先使用托管 PostgreSQL/Kafka/Object Storage；
- 私有化标准部署使用 Kubernetes 或 K3s；
- 小型一体机使用 K3s 单节点/小集群；
- Docker Compose 仅用于开发环境；
- Operator 只有在团队具备 Kubernetes 运维能力时引入。

可选 Operator：

- Strimzi for Kafka；
- CloudNativePG for PostgreSQL；
- Flink Kubernetes Operator（仅在引入 Flink 后）。

## 14.3 供应链与安全

建议：

- 不使用 floating latest 镜像；
- 依赖版本锁定；
- CI 生成 SBOM；
- 使用 Syft/Grype 或等效工具做镜像与依赖扫描；
- 做开源许可证扫描；
- 所有第三方组件记录许可证、版本、用途、是否分发、是否修改源码。

---

# 第 15 章 性能工程约束

以下要求是 Go 技术路线成立的前提，必须作为工程纪律写入开发规范。

## 15.1 批量优先

- Kafka 热路径传输 CanonicalBatch；
- TSDB 写入必须批量；
- 对象存储归档批量；
- 质量统计批量聚合；
- Redis/Valkey 批量或 pipeline 操作。

## 15.2 禁止逐点高成本操作

禁止：

- 每点一次 Redis roundtrip；
- 每点一次 PostgreSQL 查询；
- 每点一次 TSDB 单行写入；
- 每点一次 JSON 序列化/反序列化；
- 每点重复传输 tenant/device/schema/codec 等批量级字段。

## 15.3 受控并发

- 使用固定大小 worker pool；
- 使用有界 channel/队列；
- 禁止每消息无界创建 goroutine；
- Kafka consumer 必须能 pause/resume 或停止拉取形成背压；
- 所有 IO 必须有 context timeout。

## 15.4 内存与 GC

- 热路径减少对象分配；
- 复用 buffer，但禁止不安全的跨协程复用；
- 使用 pprof 定期分析 heap/allocs/goroutine；
- 大对象避免进入内存，优先流式处理；
- 波形块数据不进入 Kafka 大消息通道。

## 15.5 质量扫描

- 50 万通道不能使用一通道一个 goroutine/timer；
- 使用分片扫描、时间桶扫描和批量状态更新；
- 静默检测允许秒级/分钟级延迟，不必逐点实时计时。

## 15.6 Kafka 压缩与批大小

- 根据实测选择 zstd 或 lz4；
- batch size 与 linger 必须显式配置；
- 消费端批量处理；
- producer/consumer buffer 必须设置上限。

---

# 第 16 章 许可证与商业化约束

许可证不是法律细节，而是技术选型约束。以下组件必须在正式定版前完成审查。

| 组件 | 当前情况 | 影响 |
|---|---|---|
| EMQX | 5.9+ BSL 1.1，集群和托管/嵌入式使用有限制 | 中心 Broker 可能需要商业授权 |
| TDengine | OSS 核心 AGPLv3 | 闭源商业交付/嵌入需法务评估或商业授权 |
| MinIO | AGPLv3/商业分发策略变化 | 私有化对象存储不能无条件默认 |
| TimescaleDB | Apache 2.0 与 TSL/Community 功能并存 | 自托管与对外 DBaaS 边界需确认 |
| Redis | Redis/Valkey 许可证路线分化 | 新平台建议使用 Valkey |
| Grafana 等运维组件 | 部分组件采用 AGPL 等许可 | 内部使用和再分发边界需确认 |

建议决策：

```text
如果允许商业授权：EMQX/TDengine/商业对象存储可进入首选
如果严格开源许可优先：优先评估 VerneMQ/IoTDB/SeaweedFS/Ceph/Valkey
```

---

# 第 17 章 分阶段落地组合

## 17.1 阶段一：MVP 最小闭环

```text
React + TypeScript + Vite + Ant Design
Go backend
Kratos v3 + proto-first 契约链
PostgreSQL + pgx/sqlc
Kafka + franz-go
EMQX/VerneMQ 其中之一
Go pipeline（标准化/校验/基础质量/去重）
Protobuf CanonicalBatch
Valkey
初始时序库候选之一
S3 对象存储
基础 OHS 查询 API
基础审计
```

阶段一必须落地：

- CanonicalBatch 物理批模型；
- qualityMask；
- 原始报文归档；
- 死信；
- 幂等键；
- 批量写库；
- 基础链路追踪；
- 插件 SPI 雏形。

## 17.2 阶段二：数据服务完备化

```text
订阅分发服务
游标拉取/补数
质量分析服务 qualityd
缺口/静默/漂移事件
死信重放与原始报文重解析
命令生命周期
文件/波形服务
导出服务
版本治理
计量与消费者视图
```

## 17.3 阶段三：工业级能力

```text
边缘 Agent
边缘缓存与断网续传
波形治理与事件触发留存
冷热分层
OPC UA/Modbus/TCP/UDP 插件体系
OTA
租户配额精细化
高可用与容灾
```

## 17.4 阶段四：平台化成熟

```text
插件管理与灰度
Schema Registry 完备
数据目录
自服务应用门户
沙箱与契约测试工具
血缘完备
多地域/多集群
可选 Flink/ClickHouse 分析扩展
```

---

# 第 18 章 POC 与验证计划

## 18.1 Go 数据管线 POC

目标：

- 验证 Go 管线能否满足设计中心档两倍以上处理负载；
- 验证批量化和背压设计；
- 验证在线处理与重放共用逻辑。

必须测试：

```text
持续负载：40,000 点/秒以上
峰值冲击：500,000 点/秒短时
补传风暴：10~30 倍放大
乱序/重复/迟到数据比例注入
Kafka 积压与恢复
TSDB 短时不可用后的追平
CPU、内存、GC、p50/p99 延迟
```

## 18.2 MQTT Broker POC

候选：EMQX vs VerneMQ。

测试项：

- 20 万连接目标路径；
- 重连风暴；
- TLS/mTLS；
- QoS 0/1/2；
- 会话恢复；
- Broker 节点故障；
- 集群扩缩容；
- 消息积压；
- 运维工具和监控；
- 许可证与商业授权成本。

## 18.3 时序库 POC

候选：TDengine vs IoTDB vs TimescaleDB。

必须测试：

```text
持续写入：40,000 点/秒以上
峰值冲击：500,000 点/秒
乱序写入
补传写入
per-point qualityMask 存储开销
压缩率
单设备时间范围查询
多通道聚合查询
最新值查询
1,500 QPS 峰值查询路径
数据保留/TTL
租户删除/退出
故障恢复
备份还原
```

专项验证：

```text
first-write-wins 是否可实现
同键不同值冲突是否可识别
原始值是否会被覆盖
冲突数据如何进入旁路存储
```

## 18.4 插件 POC

测试项：

- WASM codec 单核吞吐；
- WASM 内存/超时限制有效性；
- 插件热加载；
- 版本切换与灰度；
- 插件异常隔离；
- 原生 Go codec 与 WASM codec 性能差。

## 18.5 质量扫描 POC

测试项：

- 50 万通道 lastDataTime 扫描成本；
- 静默状态机变更风暴；
- 大量设备同时离线/恢复时事件洪峰；
- 缺口打开/关闭状态正确性；
- PostgreSQL/Valkey 在质量状态存储下的负载。

## 18.6 Kratos 与 proto-first 契约链 POC

目标：验证 Kratos v3 + proto-first 全链路可行性。

端到端骨架接口：

```text
POST /openapi/v1/devices
GET  /openapi/v1/devices/{deviceId}
POST /openapi/v1/telemetry/query
POST /openapi/v1/commands
POST /openapi/v1/subscriptions
stream TelemetryPoints（SSE）
```

必须验证：

```text
错误模型：custom error encoder 输出平台统一错误结构（code/message/details/traceId）
OpenAPI 生成质量：oneof/optional/enum/分页/FieldMask/错误 schema
前端生成链：proto → openapi.yaml → TS client → React/TanStack Query 可用性
canonical JSON：int64 字符串、optional/default 省略、enum、bytes
流式订阅：SSE 经 APISIX/Ingress 转发、断线重连、背压、内存
middleware：认证、租户上下文、审计、限流、protovalidate
性能：1,500 QPS 峰值下 protojson 编解码开销可接受
```

降级预案：若 OpenAPI 生成质量或流式能力不满足要求，回退 OpenAPI-first（chi + oapi-codegen），proto 仅用于内部编码——两条路线都必须保持单一契约源，不允许双源并行。

---

# 第 19 章 架构决策记录建议

建议将以下内容固化为 ADR。

| ADR | 决策 | 状态建议 |
|---|---|---|
| ADR-01 | 后端主语言选 Go | 建议接受 |
| ADR-02 | Java 仅用于 OPC UA/Flink 等局部例外 | 建议接受 |
| ADR-03 | 一期不默认引入 Flink，采用 Go 批量流式管线 | 建议接受 |
| ADR-04 | 内部热路径使用 CanonicalBatch + Protobuf | 建议接受 |
| ADR-05 | quality 在热路径使用 bitmask，不使用字符串数组 | 建议接受 |
| ADR-06 | codec 插件不使用 Go native plugin，采用内置 + WASM/进程沙箱两级体系 | 建议接受 |
| ADR-07 | proto 为唯一契约源，OpenAPI/AsyncAPI/TS client 为生成物，禁止手写双源 | 建议接受 |
| ADR-08 | 时序库定版必须以 first-write-wins/conflict detection POC 为前置条件 | 必须接受 |
| ADR-09 | 外部消费者不得直连内部 Kafka/时序库，必须经 OHS | 必须接受 |
| ADR-10 | 许可证与商业授权是技术选型前置门槛 | 必须接受 |
| ADR-11 | 原始报文必须归档并支持重解析 | 必须接受 |
| ADR-12 | 平台默认不追求端到端 exactly-once，采用至少一次 + 幂等 | 必须接受 |
| ADR-13 | 服务框架采用 Kratos v3，限于控制面/OHS/订阅管理，不侵入数据热路径 | 建议接受 |
| ADR-14 | 前端 TypeScript client 从生成的 OpenAPI 生成，不以实验性 proto-to-TS 插件为生产主链路 | 建议接受 |
| ADR-15 | 外部错误契约通过 custom error encoder 适配，不直接暴露 Kratos 默认错误结构 | 建议接受 |
| ~~ADR-16~~ | ~~时序库必须保持国产化可切换~~ **已撤销（2026-12-09）**：政策风险评估后决定不承接国产化切换义务，TimescaleDB 直接定版；接口抽象作为常规工程实践保留，但不承担 TDengine adapter 持续维护义务 | 已撤销 |

---

# 第 20 章 待确认输入

以下输入会影响最终定版：

1. **商业化交付模式**：内部项目、客户项目交付、产品销售、SaaS 或嵌入式解决方案；
2. **许可证策略**：是否接受 EMQX/TDengine/MinIO 等商业授权成本；
3. **私有化环境**：客户是否已有 Kafka、PostgreSQL、对象存储、Kubernetes；
4. **OPC UA 重要性**：是否必须中心侧/边缘侧原生支持，性能与认证要求如何；
5. **codec 插件来源**：仅平台自研，还是需要第三方/生态插件；
6. **查询模式细节**：单设备历史、多设备聚合、最新值、导出的比例；
7. **延迟目标**：端到端 p99、订阅分发延迟、补传恢复时间；
8. **数据保留策略**：热温冷各层实际保留周期和业主合同约束；
9. **团队运维能力**：Kubernetes、Kafka、TSDB、对象存储是否有明确 owner；
10. **时序库 POC 结果**：已完成（2026-12-09，`poc/tsdb/RESULTS.md`）——TimescaleDB 主选定版，正确性语义验证通过；
11. ~~国产化政策口径~~（2026-12-09 已结案：不承接国产化切换义务，TimescaleDB 直接定版）。

---

# 参考资料

## 官方文档与许可证

- [Apache Kafka 4.0 Release Announcement](https://kafka.apache.org/blog/2025/03/18/apache-kafka-4.0.0-release-announcement/)
- [Apache Flink APIs](https://nightlies.apache.org/flink/flink-docs-stable/docs/dev/overview/)
- [franz-go Kafka client](https://github.com/twmb/franz-go)
- [wazero WebAssembly runtime](https://wazero.io/)
- [EMQX Licensing FAQ](https://www.emqx.com/en/content/license-faq)
- [VerneMQ GitHub](https://github.com/vernemq/vernemq)
- [TDengine Go Client](https://docs.tdengine.com/developer-guide/connectors-reference/go/)
- [TDengine Open Source / AGPLv3](https://tdengine.com/open-source/)
- [Apache IoTDB Go Native API](https://iotdb.apache.org/UserGuide/latest/API/Programming-Go-Native-API.html)
- [Apache IoTDB LICENSE](https://github.com/apache/iotdb/blob/master/LICENSE)
- [TimescaleDB Licensing](https://www.tigerdata.com/legal/licenses)
- [TimescaleDB Upsert](https://www.tigerdata.com/docs/build/data-management/write-data/upsert)
- [TDengine Data Ingestion / duplicate timestamp overwrite](https://docs.tdengine.com/quick-start/write-data/)
- [IoTDB Write Data / duplicate timestamp overwrite](https://iotdb.apache.org/UserGuide/latest/Basic-Concept/Write-Data_apache.html)
- [MinIO AGPLv3 Compliance](https://github.com/minio/minio/blob/master/COMPLIANCE.md)
- [Valkey](https://valkey.io/)
- [Kratos 官方文档](https://go-kratos.dev/docs/getting-started/start/)
- [Kratos API Definition and Generation](https://go-kratos.dev/docs/component/api/)
- [Kratos HTTP Streaming（SSE/WebSocket）](https://go-kratos.dev/docs/component/transport/http-streaming/)
- [Kratos Errors](https://go-kratos.dev/docs/component/errors/)
- [Kratos Project Layout](https://go-kratos.dev/docs/intro/layout/)
- [protoc-gen-typescript-http（实验性）](https://github.com/go-kratos/protoc-gen-typescript-http)

## 内部文档

- [物联网数据平台总体设计方案](./iot-data-platform-design.md)
