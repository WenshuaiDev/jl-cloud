package app

import (
	"errors"
	"time"

	platformapp "github.com/WenshuaiDev/jl-cloud/shared/platform/app"
	platformconfig "github.com/WenshuaiDev/jl-cloud/shared/platform/config"
	platformlogging "github.com/WenshuaiDev/jl-cloud/shared/platform/logging"
)

const serviceName = "iot-core"

type Config struct {
	Logging LoggingConfig `yaml:"logging"`
	Admin   AdminConfig   `yaml:"admin"`
	Kratos  KratosConfig  `yaml:"kratos"`
}

type LoggingConfig struct {
	Level  string `yaml:"level" env:"IOT_CORE_LOG_LEVEL"`
	Format string `yaml:"format" env:"IOT_CORE_LOG_FORMAT"`
}

type AdminConfig struct {
	Listen          string                  `yaml:"listen" env:"IOT_CORE_ADMIN_LISTEN"`
	ShutdownTimeout platformconfig.Duration `yaml:"shutdown_timeout" env:"IOT_CORE_ADMIN_SHUTDOWN_TIMEOUT"`
	EnablePprof     bool                    `yaml:"enable_pprof" env:"IOT_CORE_ADMIN_ENABLE_PPROF"`
}

type KratosConfig struct {
	HTTPListen string `yaml:"http_listen" env:"IOT_CORE_KRATOS_HTTP_LISTEN"`
	GRPCListen string `yaml:"grpc_listen" env:"IOT_CORE_KRATOS_GRPC_LISTEN"`
}

func DefaultConfig() *Config {
	return &Config{
		Logging: LoggingConfig{
			Level:  "info",
			Format: "json",
		},
		Admin: AdminConfig{
			ShutdownTimeout: platformconfig.Duration(5 * time.Second),
		},
	}
}

func (c *Config) Validate() error {
	return errors.Join(
		platformlogging.Validate(c.Logging.Level, c.Logging.Format),
		platformconfig.ValidateListenAddress("admin.listen", c.Admin.Listen),
		platformconfig.ValidatePositiveDuration("admin.shutdown_timeout", c.Admin.ShutdownTimeout),
		platformconfig.ValidateListenAddress("kratos.http_listen", c.Kratos.HTTPListen),
		platformconfig.ValidateListenAddress("kratos.grpc_listen", c.Kratos.GRPCListen),
	)
}

func (c *Config) Runtime() platformapp.RuntimeConfig {
	return platformapp.RuntimeConfig{
		LogLevel:             c.Logging.Level,
		LogFormat:            c.Logging.Format,
		AdminListen:          c.Admin.Listen,
		AdminShutdownTimeout: c.Admin.ShutdownTimeout.Duration(),
		AdminEnablePprof:     c.Admin.EnablePprof,
	}
}

var Definition = platformapp.Definition[Config]{
	ServiceName: serviceName,
	NewConfig:   DefaultConfig,
	Runtime:     (*Config).Runtime,
}
