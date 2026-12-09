# ADR-0003: In-process telemetry pipeline and single normalized output topic

## Status

Accepted

## Context

The original topic topology used chained telemetry topics (`iot.raw.v1` -> `iot.decoded.v1` -> `iot.normalized.v1`). That shape optimizes for independently scalable pipeline stages, but the first implementation stages—decode, normalize, validate, and quality assessment—are all pure CPU transformations over the same message batch. They scale as one unit in practice.

The center sizing point is about 20k points/second on average. At that scale, two additional serialize/network/deserialize hops buy no useful isolation while increasing latency, operational surface area, schema compatibility work, and lag monitoring. Keeping raw device payloads in Kafka also conflicts with the discipline that large raw payloads should not be put into Kafka.

## Decision

Use an in-process pipeline in `iot-access` for the MQTT/EMQX ingestion path:

```text
EMQX/MQTT
  -> iot-access
       decode
       normalize
       validate
       quality
  -> Kafka topic iot.normalized.v1
```

The telemetry topic set is:

```text
iot.normalized.v1
iot.quarantine.v1
iot.device-event.v1
iot.command-event.v1
iot.quality-event.v1
iot.management-outbox.v1
```

`iot.raw.v1` and `iot.decoded.v1` are not part of the architecture and are not pre-created.

Kafka partition keys for device telemetry use `tenantId + deviceId`. `iot.quarantine.v1` remains the low-volume poison/dead-letter channel. Quality bits travel with each point; `iot.quality-event.v1` is reserved for lower-frequency semantic events such as gap closure, conflicts, and silence transitions.

Raw-payload archival is an asynchronous object-storage side path from `iot-access`. It must be batched, must not block the primary pipeline, and failures must produce alerts rather than silently losing observability. Replay and reparse jobs read archived raw payloads from object storage and reuse the same pure pipeline logic as online ingestion. `rawPayloadRef` may be generated deterministically before the archive write completes.

This decision is scoped to MQTT/EMQX ingestion. Direct TCP/UDP ingestion has no broker redelivery semantics and requires a separate durability design (device/edge retransmission, local durable spool, or a future ADR exception).

## Invariants

For MQTT QoS1/QoS2-style ingress, the broker acknowledgment must happen only after durable handling:

```text
pipeline success -> Kafka produce acknowledged -> MQTT ack
classification failure -> quarantine written -> MQTT ack
```

A message must not be acknowledged merely because it entered an in-memory queue. Kafka producer internals may still batch, compress, and linger for efficiency; the ordering requirement concerns the durable result visible to the ingestion pipeline.

## Consequences

- Fewer topics, lower latency, less serialization overhead, and simpler operational scaling.
- Pipeline stages remain pure reusable functions and can still be tested independently.
- Horizontal scaling is by `iot-access` instances and Kafka partitions rather than artificial per-stage topics.
- Replays depend on object-storage archival being implemented and monitored; there is no Kafka raw-topic fallback.
- Reintroducing chained raw/decoded topics requires a new ADR with measured evidence.
