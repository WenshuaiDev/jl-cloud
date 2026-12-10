# ADR-0005: Service-owned configuration schemas

## Status

Accepted

## Context

Services in the monorepo have different operational and dependency configuration needs. The initial bootstrap placed a concrete `service/admin/logging` YAML schema in `shared/platform/config` and loaded the same file twice: once as platform base configuration and once as service configuration. This inverted ownership, made schema evolution require shared-library changes, and provided no strict unknown-field, defaulting, validation, or explicit environment-override lifecycle.

The platform also needs a clear boundary between process configuration and infrastructure constructor inputs. If service YAML directly exposes third-party client structures, operational configuration becomes coupled to implementation details.

## Decision

`shared/platform/config` is mechanism-only. It provides strict single-document YAML decoding, explicit environment-variable binding, validation hooks, generic duration parsing, and validation helpers. It must not define concrete service or infrastructure YAML schema types.

Each service owns its complete process configuration schema in `internal/app`:

```text
Config
DefaultConfig
Validate
Runtime mapping
Definition
```

`shared/platform/app` loads the service configuration once through the service `Definition`, then consumes only the abstract `RuntimeConfig` required for logging, admin server, and lifecycle bootstrap. It does not know service YAML keys.

Configuration precedence is fixed:

```text
service defaults < YAML file < explicitly tagged environment variables
```

Unknown YAML fields fail startup. `-config` is required so the loaded file does not depend implicitly on the process working directory. Process configuration is immutable after startup.

Service name and version are code/build metadata, not YAML keys. Secrets are supplied through explicit environment or secret-manager injection and are not committed as real production values.

Infrastructure packages expose constructor parameter types named `Options`, such as `kafka.Options` and `postgres.Options`. These types are not serialized configuration schema and must not carry `yaml` or `env` tags. Services define operator-facing schema and map it to these options during manual dependency injection.

Tenant, product, device, codec, quality, quota, subscription, and other business configuration are control-plane data. They must not be placed in service process YAML.

## Consequences

- Service configuration can evolve independently without changing shared platform packages.
- Small amounts of operational schema duplication across services are intentional and preferred over a shared schema that grows into a coupling point.
- Configuration errors fail fast with strict decoding and validation instead of appearing later as runtime behavior.
- Architecture checks forbid serialized configuration tags in `shared/platform`, preventing schema ownership from drifting back into shared code.
- Build/release tooling must inject service version and git commit rather than relying on YAML identity fields.
