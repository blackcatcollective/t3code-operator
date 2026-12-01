package environment

import (
	"strings"
	"testing"
)

func validConfig() Config {
	return Config{
		DefaultImage:     "registry.example/env:latest",
		NightlyImage:     "registry.example/env-nightly:latest",
		HostnameSuffix:   "-t3.example.dev",
		GatewayName:      "gw",
		GatewayNamespace: "gw-system",
		AuthURL:          "http://auth.example/outpost.goauthentik.io/auth/traefik",
		ImagePullSecret:  "pull",
	}
}

func TestConfigValidateAcceptsCompleteConfig(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
}

func TestConfigValidatePullSecretIsOptional(t *testing.T) {
	cfg := validConfig()
	cfg.ImagePullSecret = ""
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
}

func TestConfigValidateReportsEveryMissingFlag(t *testing.T) {
	err := Config{}.Validate()
	if err == nil {
		t.Fatal("Validate() = nil, want error")
	}
	for _, flag := range []string{"--environment-image", "--environment-nightly-image", "--hostname-suffix", "--gateway-name", "--gateway-namespace", "--auth-url"} {
		if !strings.Contains(err.Error(), flag) {
			t.Errorf("error %q does not mention %s", err, flag)
		}
	}
}
