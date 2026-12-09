# MQTT Broker POC 结果报告

> 测试日期：2026-12-09。环境：macOS arm64 笔记本，Docker Desktop，单节点容器。
> 候选版本：EMQX 6.3.3、VerneMQ 2.2.1。客户端：paho.mqtt.golang（MQTT 3.1.1）。
> 原始数据：`results/emqx.json`、`results/vernemq.json`。测试工具：`harness/`（可重复执行）。

## 0. 结论先行

**两者在功能行为上都能满足一期需求；决策的真正变量是许可证成本、集群运维成熟度和 20 万连接路径，而不是功能差异。**

| 维度 | EMQX 6.3.3 | VerneMQ 2.2.1 |
|---|---|---|
| 功能行为矩阵（M1~M9） | 全部通过（详见第 2 节，含 1 项规范允许的差异） | 全部通过 |
| 许可证 | **BSL 1.1（5.9 起）——商用/集群/嵌入式交付需商务确认，是主要风险** | **Apache 2.0——干净** |
| 运维工具链 | Dashboard + REST API + Prometheus + CLI，最成熟 | vmq-admin CLI + Prometheus（344 项指标），无 Dashboard |
| 20 万连接路径 | 官方背书充分（国内案例多），但**本 POC 无法验证量级** | 官方有大规模案例（如汽车/能源行业），同样无法本机验证 |
| 重连风暴（300 并发，本机） | 首次 261/300（冷启动瞬态），复测 4 轮全部 300/300 | 首轮即 300/300 |
| 补传风暴（2000 条突发） | 4329 条/秒，零丢失 | 3508 条/秒，零丢失 |

**建议**：维持选型文档结论——首选 EMQX 但把许可证商务确认作为前置门槛；若许可证成本或条款不可接受，VerneMQ 作为功能等价的备选，其在运维工具链上的差距可以用 Prometheus + Grafana + 自研管理界面弥补（平台本来就有自己的控制台）。

---

## 1. 测试矩阵与结果

| # | 测试项 | EMQX | VerneMQ | 说明 |
|---|---|---|---|---|
| M1 | QoS 0/1/2 收发正确性 | PASS | PASS | 各 50 条全部送达 |
| M2 | 持久会话离线消息（QoS1） | PASS 100/100 | PASS 100/100 | 断连期间消息完整排队，重连后全量投递 |
| M3 | QoS0 订阅的离线行为 | **OBSERVE：离线消息仍被排队投递** | PASS：不排队 | 见第 2 节差异分析 |
| M4 | 重连风暴（300 并发） | PASS（首轮 261/300，复测 4×300/300） | PASS 300/300 | 见第 2 节 |
| M5 | 单主题顺序性（1000 条） | PASS 严格有序 | PASS 严格有序 | |
| M6 | retained 消息 | PASS | PASS | |
| M7 | 共享订阅 $share | PASS 50/50 均摊无重复 | PASS 均摊无重复 | 消费端负载均衡能力具备 |
| M8 | 监控端点 | PASS Prometheus + REST + current monitors | PASS Prometheus 344 项指标 | 见第 3 节 |
| M9 | 补传风暴 2000 条 | PASS 零丢失 | PASS 零丢失 | |

## 2. 关键行为差异（运营意义）

### M3：QoS0 订阅的离线排队

- **EMQX**：持久会话+QoS0 订阅，离线期间的消息**仍被排队**，重连后投递（实测 50/50）。
- **VerneMQ**：同场景**不排队**（实测 0/50）。

MQTT 3.1.1 规范对此是"MAY"——两者都合规。但运营含义不同：

- 平台设备的离线消息主要走 QoS1+，此差异对主链路无影响；
- EMQX 的行为意味着离线队列内存占用会更高（QoS0 流量也排队），容量规划时注意；
- 若某些低价值高频通道想用 QoS0 降低开销，EMQX 下离线堆积风险更大——VerneMQ 行为反而更符合直觉预期。**此项不构成选型倾向，但需写入运营手册。**

### M4：重连风暴

EMQX 首轮（容器启动后约 2 分钟、前几项测试刚结束）出现 261/300，**随后 4 轮复测全部 300/300**。判断为冷启动/资源瞬态而非系统性问题，但诚实记录：笔记本环境下无法区分是 broker 端还是 docker-proxy/NAT 端瞬态。**重连风暴的权威结论必须在正式环境以生产 TLS 终结形态复测**——现场 4G 弱网环境下，数千设备因基站/断电恢复同时回连是真实场景。

## 3. 监控与运维能力实测

### EMQX

- Prometheus：`/api/v5/prometheus/stats`（需 bearer token；6.x 起 REST API 不再接受 dashboard basic auth 直接调用，**必须走 login 换 token 或创建 API key**——这是 6.x 运维接入的实测坑，自动化脚本要按此写）
- 指标齐全：`emqx_connections_count`、`emqx_sessions_count`、消息速率等；`monitor_current` 含实时连接、掉话率、durable session 等运营指标
- 实测发现 `license_quota: 10000000` 字段——许可证配额内嵌在产品中，BSL 商业约束是产品级强制的
- Dashboard 全功能：连接/会话/订阅/规则/集群管理可视化

### VerneMQ

- Prometheus：`:8888/metrics` 无认证直接暴露，344 行指标，按 node/mqtt_version 维度细分报文类型计数
- `vmq-admin` CLI：会话/集群/插件管理（实测 `cluster show` 正常）
- 无 Dashboard——运营可视化需自建（Prometheus+Grafana 即可覆盖监控，但连接级诊断/会话管理界面需投入）

## 4. 许可证与商业约束（法务确认项）

| | EMQX | VerneMQ |
|---|---|---|
| 许可证 | BSL 1.1（5.9+；6.x 延续） | Apache 2.0 |
| 自用/内部平台 | 一般允许（BSL 授予非竞争使用） | 无限制 |
| 随产品私有化交付客户 | **需商务确认（嵌入式/OEM 条款）** | 无限制 |
| 集群/商业支持 | 商业版功能边界需确认 | 全功能开源，商业支持需第三方 |
| 风险定性 | 成本与条款不确定性 | 生态与维护节奏风险（核心团队规模小） |

## 5. 本 POC 未覆盖、必须转入正式环境验证的项

1. **20 万连接路径**：笔记本无法验证。需在正式环境按生产形态（TLS 终结位置、keepalive 分布、会话持久化配置）做连接爬坡与内存曲线测量
2. **集群行为**：节点故障转移、会话迁移、扩缩容——单节点 POC 无意义，需 3 节点集群环境
3. **TLS/mTLS 性能税**：两者均支持（文档确认），但 TLS 终止在 broker 还是前置 LB 的架构决策影响 20 万连接可行性，需在正式环境实测
4. **MQTT 5.0 特性**：本 POC 客户端为 3.1.1。5.0 的共享订阅标准化、消息过期、主题别名对平台有价值，设备端支持情况需调研
5. **认证集成**：两者都支持多种认证后端（EMQX 内置数据库/HTTP/Redis/PG；VerneMQ 插件化）。平台"设备认证+服务端租户推导"的集成成本需在垂直切片阶段实测
6. **补传风暴量级**：本机 2000 条/4 秒级；生产场景为数千设备×数万点级，需在正式环境放大验证 broker 排队与内存行为

## 6. 复现方法

```bash
# EMQX
cd poc/mqtt/compose && docker compose -f emqx.compose.yaml up -d
cd ../harness && go run . -broker emqx -test all -out ../results/emqx.json

# VerneMQ
cd poc/mqtt/compose && docker compose -f vernemq.compose.yaml up -d
cd ../harness && go run . -broker vernemq -test all -out ../results/vernemq.json
```
