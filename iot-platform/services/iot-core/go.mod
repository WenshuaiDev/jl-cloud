module github.com/WenshuaiDev/jl-cloud/iot-platform/services/iot-core

go 1.27.0

require (
	github.com/WenshuaiDev/jl-cloud/iot-platform/controlapi v0.0.0
	github.com/WenshuaiDev/jl-cloud/shared/platform v0.0.0
	github.com/go-kratos/kratos/v3 v3.0.0
	google.golang.org/grpc v1.85.1
	google.golang.org/protobuf v1.36.12
)

require (
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/go-playground/form/v4 v4.3.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/gorilla/mux v1.8.1 // indirect
	github.com/gorilla/websocket v1.5.3 // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/prometheus/client_golang v1.25.0 // indirect
	github.com/prometheus/client_model v0.6.3 // indirect
	github.com/prometheus/common v0.72.0 // indirect
	github.com/prometheus/procfs v0.22.0 // indirect
	golang.org/x/net v0.60.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.42.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20261208174415-ec42e8b014cb // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261202194610-22e8acf14972 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace github.com/WenshuaiDev/jl-cloud/shared/platform => ../../../shared/platform
