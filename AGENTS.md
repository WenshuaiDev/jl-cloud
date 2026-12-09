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
