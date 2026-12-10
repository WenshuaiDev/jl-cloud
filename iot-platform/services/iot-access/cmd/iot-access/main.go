package main

import (
	"os"

	iotaccessapp "github.com/WenshuaiDev/jl-cloud/iot-platform/services/iot-access/internal/app"
	platformapp "github.com/WenshuaiDev/jl-cloud/shared/platform/app"
)

var (
	gitCommit = "unknown"
	version   = "dev"
)

func main() {
	os.Exit(platformapp.Main[iotaccessapp.Config](
		platformapp.BuildInfo{Version: version, GitCommit: gitCommit},
		iotaccessapp.Definition,
		iotaccessapp.Assemble,
	))
}
