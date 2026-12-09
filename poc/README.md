# POC 验证总览

> 本文档是平台 MVP 前置验证的入口。验证计划定义见 `docs/iot-tech-selection.md` 第 18 章。
> 原则：**正确性语义在本机可得出确定结论；规模类指标（20 万连接、50 万点/秒）本机只能测相对行为，最终结论需在正式环境补测。**

## 已完成 POC

| POC | 状态 | 报告 | 核心结论 |
|---|---|---|---|
| 时序库（TDengine/IoTDB/TimescaleDB） | ✅ 2026-12-09 | [tsdb/RESULTS.md](tsdb/RESULTS.md) | **正确性语义是唯一决定性差异**：只有 TimescaleDB 能原生保证首值不可变+冲突识别；定版 Timescale 主选、IoTDB 许可证驱动次选。**补充约束（ADR-16）**：国产化可切换性为强制要求——正确性必须数据库无关，Timescale 键保护仅作机会性增强；本 harness 将进化为 TSAL adapter 契约测试套件，TDengine adapter 须持续维护（见选型文档 11.7） |
| MQTT Broker（EMQX/VerneMQ） | ✅ 2026-12-09 | [mqtt/RESULTS.md](mqtt/RESULTS.md) | **功能行为两者均满足一期需求**；决策变量是许可证成本与集群运维成熟度，维持 EMQX 首选+许可证前置确认、VerneMQ 备选 |

## ADR-08 前置条件状态

> "时序库定版必须以 first-write-wins/conflict detection POC 为前置条件" —— **已满足**。
> 实测证据：TimescaleDB 唯一约束+`ON CONFLICT DO NOTHING` 原子实现首值不可变（含压缩数据），TDengine/IoTDB 仅能通过有竞态的应用侧读前检测近似（成本 1.5x/9.5x 且不解决竞态）。

## 目录结构

```
poc/
├── tsdb/
│   ├── harness/    Go 测试工具（场景生成/三库适配/语义+性能实验 T1~T10）
│   ├── results/    原始测量 JSON
│   └── RESULTS.md  结论报告
└── mqtt/
    ├── harness/    Go 测试工具（M1~M9 行为矩阵）
    ├── compose/    broker 单机部署
    ├── results/    原始测量 JSON
    └── RESULTS.md  结论报告
```

## 待执行 POC（按选型文档第 18 章，优先级排序）

| POC | 阻塞什么 | 建议时机 |
|---|---|---|
| Kratos v3 + proto-first 契约链（18.6） | 垂直切片的框架决策 | **下一个执行**，与 monorepo 骨架同步 |
| Go 数据管线（18.1） | 数据热路径架构定稿 | 垂直切片完成后，用真实管线代码测 |
| 补传/重连风暴正式环境放大验证 | 接入层容量定稿 | 有正式环境后 |
| 插件体系（18.4） | codec SPI 定稿 | 阶段二之前 |
| 质量扫描（18.5） | 质量体系实现 | 阶段二之前 |

## 许可证法务确认清单（阻塞性，转采购/法务）

1. **TimescaleDB TSL**：压缩（columnstore）功能的私有化交付许可——若否决，退化路径见 tsdb/RESULTS.md 第 4 节
2. **EMQX BSL 1.1**：集群商用/嵌入式交付条款与成本
3. TDengine AGPLv3（已不推荐，仅存档备查）
