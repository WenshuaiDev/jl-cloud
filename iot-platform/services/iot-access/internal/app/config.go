package app

import (
	"errors"
	"time"

	platformapp "github.com/WenshuaiDev/jl-cloud/shared/platform/app"
	platformconfig "github.com/WenshuaiDev/jl-cloud/shared/platform/config"
	platformlogging "github.com/WenshuaiDev/jl-cloud/shared/platform/logging"
)

const serviceName = "iot-access"

type Config struct {
	Logging LoggingConfig `yaml:"logging"`
	Admin   AdminConfig   `yaml:"admin"`
}

type LoggingConfig struct {
	Level  string `yaml:"level" env:"IOT_ACCESS_LOG_LEVEL"`
	Format string `yaml:"format" env:"IOT_ACCESS_LOG_FORMAT"`
}

type AdminConfig struct {
	Listen          string                  `yaml:"listen" env:"IOT_ACCESS_ADMIN_LISTEN"`
	ShutdownTimeout platformconfig.Duration `yaml:"shutdown_timeout" env:"IOT_ACCESS_ADMIN_SHUTDOWN_TIMEOUT"`
	EnablePprof     bool                    `yaml:"enable_pprof" env:"IOT_ACCESS_ADMIN_ENABLE_PPROF"`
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
