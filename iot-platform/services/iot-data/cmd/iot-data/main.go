package main

import (
	"os"

	iotdataapp "github.com/WenshuaiDev/jl-cloud/iot-platform/services/iot-data/internal/app"
	platformapp "github.com/WenshuaiDev/jl-cloud/shared/platform/app"
)

var (
	gitCommit = "unknown"
	version   = "dev"
)

func main() {
	os.Exit(platformapp.Main[iotdataapp.Config](
		platformapp.BuildInfo{Version: version, GitCommit: gitCommit},
		iotdataapp.Definition,
		iotdataapp.Assemble,
	))
}
