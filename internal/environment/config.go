package environment

import (
	"errors"
	"fmt"
)

type Config struct {
	DefaultImage     string
	NightlyImage     string
	HostnameSuffix   string
	GatewayName      string
	GatewayNamespace string
	AuthURL          string
	ImagePullSecret  string
}

func (c Config) Validate() error {
	var errs []error
	for _, required := range []struct{ flag, value string }{
		{"--environment-image", c.DefaultImage},
		{"--environment-nightly-image", c.NightlyImage},
		{"--hostname-suffix", c.HostnameSuffix},
		{"--gateway-name", c.GatewayName},
		{"--gateway-namespace", c.GatewayNamespace},
		{"--auth-url", c.AuthURL},
	} {
		if required.value == "" {
			errs = append(errs, fmt.Errorf("%s is required", required.flag))
		}
	}
	return errors.Join(errs...)
}
