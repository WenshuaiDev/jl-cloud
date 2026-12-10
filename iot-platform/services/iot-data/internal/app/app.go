// Package app assembles the iot-data service components with manual
// dependency injection, keeping the cmd entrypoint thin. Ingestion, writer,
// and query components are wired here as they are implemented.
package app

import (
	"context"

	platformapp "github.com/WenshuaiDev/jl-cloud/shared/platform/app"
)

func Assemble(_ context.Context, _ *Config, _ platformapp.Deps) ([]platformapp.Component, error) {
	return nil, nil
}
