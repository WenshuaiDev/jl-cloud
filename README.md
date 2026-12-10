# jl-cloud

Multi-module Go monorepo for the IoT data platform and, later, the monitoring business system.

## Repository layout

- `shared/stream`: bounded batching and worker-pool primitives for hot paths.
- `shared/platform`: product-neutral service runtime, configuration, logging, and infrastructure client factories.
- `iot-platform/contracts`: canonical hot-path Protobuf contracts and generated Go artifacts.
- `iot-platform/controlapi`: internal control-plane API contracts. This module is separated so Kratos HTTP bindings do not become transitive dependencies of hot-path services.
- `iot-platform/pipeline`: pure normalization, validation, quality, dedupe, and ordering logic.
- `iot-platform/services/iot-access`: device access and protocol adaptation service skeleton.
- `iot-platform/services/iot-core`: tenant/device/control-plane service skeleton with a minimal Kratos `ServiceInfo` verification API.
- `iot-platform/services/iot-data`: ingestion, quality, writing, query, subscription, file, and export service skeleton.
- `iot-platform/integration`: docker-compose smoke tests.
- `deployments/dev`: local Kafka, PostgreSQL, TimescaleDB, EMQX, Valkey, and SeaweedFS dependencies.

## Common commands

```sh
make verify       # proto checks, vet/lint, race tests, service builds
make dev-up       # start development dependencies
make dev-smoke    # run compose smoke tests
make dev-down     # stop development dependencies without deleting volumes
make build        # build bin/iot-access, bin/iot-core, bin/iot-data
make proto        # regenerate committed protobuf artifacts
```

`buf` may be installed into `$(go env GOPATH)/bin` without being on `PATH`; the repository scripts fall back to that location.

Run a service locally with an explicit config path, for example:

```sh
./bin/iot-core -config iot-platform/services/iot-core/configs/dev.yaml
```

## Development dependency endpoints

| Dependency | Endpoint |
|---|---|
| Kafka | `127.0.0.1:19092` |
| PostgreSQL (business metadata) | `postgres://iot:iot-dev-password@127.0.0.1:15432/iot?sslmode=disable` |
| TimescaleDB (time-series data) | `postgres://iot_ts:iot-ts-dev-password@127.0.0.1:15433/iot_ts?sslmode=disable` |
| EMQX MQTT | `tcp://127.0.0.1:11883` |
| EMQX Dashboard | `http://127.0.0.1:18084`（dev-only，admin/dev-only-password） |
| Valkey | `127.0.0.1:16379` |
| SeaweedFS S3 | `http://127.0.0.1:18333` |

PostgreSQL and TimescaleDB are separate database instances in every environment, including local development. Business metadata must not be written to TimescaleDB, and time-series points must not be written to the metadata PostgreSQL instance.

## Engineering constraints

- Hot paths use `CanonicalBatch` + Protobuf, bounded queues, batching, worker pools, and explicit backpressure.
- Do not perform per-point PostgreSQL, Valkey, JSON, or object-storage operations on hot paths.
- `iot-platform/pipeline` is pure logic and must not import infrastructure or transport frameworks.
- Services must not import each other.
- Generated Protobuf files are committed and must not be edited manually.
