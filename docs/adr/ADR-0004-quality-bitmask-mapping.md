# ADR-0004: Quality bitmask to external quality string mapping

## Status

Accepted

## Context

The hot path uses `CanonicalPoint.quality_mask uint64` for compact transport and storage. External OHS-style payloads use a human-readable logical array such as `quality: ["VALID"]`. Without a written mapping, these two representations can drift, especially when new flags are added.

## Decision

`CanonicalPoint.quality_mask` is the sole authoritative internal representation. Bit values are defined in `iot-platform/contracts/proto/iot/telemetry/v1/quality_flags.proto`; once published, a bit value must never be reused or reinterpreted.

Storage stores the mask as an integer/bigint. It does not store JSON string arrays. Internal services pass masks, not string arrays.

External output converts the mask to a string array by removing the `QUALITY_FLAG_` prefix:

```text
QUALITY_FLAG_LATE       -> "LATE"
QUALITY_FLAG_DUPLICATE  -> "DUPLICATE"
```

Array order is ascending bit value, making output deterministic. External consumers must tolerate unknown future values.

Validity invariants:

- mask `0` means only “quality evaluation has not completed” and may exist as an internal intermediate state;
- after quality evaluation, masks with no abnormal bits must include `VALID`;
- `VALID` must not be combined with any non-VALID flag;
- external completed quality output must never be an empty array.

Mask-to-string conversion is valid for platform output. String-array-to-mask input is not trusted for ingestion: devices and external clients cannot self-declare platform-assessed quality. Quality is assessed by platform pipeline logic.

## Consequences

- Hot-path transport/storage remains compact and indexable.
- External contracts remain readable and evolvable.
- `iot-platform/pipeline/quality` must keep a protoreflect-backed drift test so every proto bit has exactly one stable external name.
- New flags require contract review but are forward-compatible for tolerant consumers.
