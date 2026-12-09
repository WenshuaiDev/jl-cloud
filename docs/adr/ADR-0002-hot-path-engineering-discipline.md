# ADR-0002: Hot-path engineering discipline

## Status

Accepted

## Context

The IoT telemetry hot path must absorb bursts, preserve batching economics, and make overload explicit. Unbounded queues, per-message goroutines, per-point storage operations, and silent drop policies would hide backpressure until production failure.

## Decision

Use `CanonicalBatch` + Protobuf as the hot-path transport unit. Shared stream primitives provide bounded queues, fixed worker pools, batch flushes by count/bytes/time, blocking backpressure, explicit `ErrQueueFull` rejection, and propagated flush errors.

Kafka remains the stream backbone, with `tenantId + deviceId` as the device telemetry partition key when producers are implemented. At-least-once delivery is assumed; correctness comes from idempotent point-level message IDs and durable offset discipline rather than Kafka EOS alone.

Kratos is limited to control-plane/OHS-style APIs. It must not become a dependency or execution model for hot-path ingestion and stream processing.

## Consequences

- Overload is visible to callers instead of being hidden by memory growth.
- Processing logic can be tested as pure pipeline code without infrastructure.
- Batcher/worker-pool behavior is covered by race-enabled tests.
- Future service implementations must justify any deviation from these constraints explicitly.
