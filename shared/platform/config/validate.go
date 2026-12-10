package config

import (
	"fmt"
	"net"
)

// ValidateListenAddress validates a host:port listen address. An empty host
// is allowed so addresses such as ":8080" remain valid.
func ValidateListenAddress(field, value string) error {
	if value == "" {
		return fmt.Errorf("%s is required", field)
	}
	if _, port, err := net.SplitHostPort(value); err != nil {
		return fmt.Errorf("%s must be a host:port listen address: %w", field, err)
	} else if port == "" {
		return fmt.Errorf("%s must include a port", field)
	}
	return nil
}

func ValidatePositiveDuration(field string, value Duration) error {
	if value.Duration() <= 0 {
		return fmt.Errorf("%s must be positive", field)
	}
	return nil
}
