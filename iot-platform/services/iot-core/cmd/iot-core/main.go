package main

import (
	"os"

	iotcoreapp "github.com/WenshuaiDev/jl-cloud/iot-platform/services/iot-core/internal/app"
	platformapp "github.com/WenshuaiDev/jl-cloud/shared/platform/app"
)

var (
	gitCommit = "unknown"
	version   = "dev"
)

func main() {
	os.Exit(platformapp.Main[iotcoreapp.Config](
		platformapp.BuildInfo{Version: version, GitCommit: gitCommit},
		iotcoreapp.Definition,
		iotcoreapp.Assemble,
	))
}
