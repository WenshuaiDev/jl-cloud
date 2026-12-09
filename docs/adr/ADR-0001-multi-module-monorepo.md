# ADR-0001: Multi-module monorepo

## Status

Accepted

## Context

The repository hosts the IoT data platform now and will later host a separate monitoring business system. A single Go module would blur service and system boundaries, while one-module-per-package would create unnecessary release and dependency overhead.

## Decision

Use a committed `go.work` multi-module monorepo. Product-neutral code lives under `shared/`; IoT platform code lives under `iot-platform/`; a future monitoring system will live in a separate top-level tree. Modules are created only for shared libraries, contracts, pure pipeline logic, deployable services, and integration tests.

`iot-platform/controlapi` is separate from `iot-platform/contracts` because Kratos HTTP generated code would otherwise make Kratos a transitive dependency of hot-path services.

`protoc-gen-go-http/v3` does not currently provide a normal release tag, so generation is pinned to an exact pseudo-version in `iot-platform/controlapi/buf.gen.yaml`; it must never be upgraded with `@latest`.

Internal modules initially require each other as `v0.0.0`; local resolution is controlled by the committed workspace. Module `go.mod` files must not commit local `replace` directives. Path-based version tags are introduced only when a module is consumed outside this repository.

## Consequences

- CI must iterate modules explicitly; root-level `go test ./...` is not sufficient.
- Internal module boundaries are visible in dependency graphs and enforceable by architecture checks.
- Service internals can evolve without becoming importable public APIs.
- `go mod tidy` needs the repository helper script because unreleased internal modules are not remotely resolvable.
