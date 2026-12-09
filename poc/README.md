# POC 前置验证

本目录包含阻塞 MVP 开工的前置技术验证。每个 POC 独立目录，内含 harness、原始结果与报告。

## 已完成

| POC | 报告 | 结论 |
|---|---|---|
| 时序库选型（ADR-08 前置） | [tsdb/RESULTS.md](tsdb/RESULTS.md) | TimescaleDB 主选定版：唯一存储层原生兜底首值不可变；压缩 19x 验证通过 |
| MQTT Broker 选型 | [mqtt/RESULTS.md](mqtt/RESULTS.md) | EMQX/VerneMQ 功能均通过，决策变量为许可证与运维生态；20 万连接量级列入正式环境验证 |
| Kratos v3 + proto-first 契约链 | [kratos/RESULTS.md](kratos/RESULTS.md) | 主路线成立：统一错误模型/middleware/canonical JSON/SSE/性能/TS client 链通过；v3 codec 陷阱已由 httpkit 固化；enum 由生成器选项解决，oneof/错误 schema 等需后处理 |

## 决策动态

- ~~ADR-16 国产化可切换性（TSAL）~~：**已撤销**（用户决策，2026-12）。直接使用 TimescaleDB，不再维护 TDengine 可切换性架构约束。TSDB POC 中的 adapter 抽象层仍可作为写入层接口设计参考。

## 通用约定

- 正确性语义类验证（幂等/冲突/乱序）在本机 Docker 可得出确定性结论
- 规模类指标（连接数/吞吐量级）本机只测相对行为，正式环境补测清单见各报告
