package main

import (
	"strings"
	"testing"

	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/tecnobrat/t3code-operator/internal/controller"
)

var requiredArgs = []string{
	"--environment-image=registry.test/environment:latest",
	"--environment-nightly-image=registry.test/environment-nightly:latest",
	"--hostname-suffix=.t3.test",
	"--gateway-name=gateway-internal",
	"--gateway-namespace=traefik",
	"--auth-url=http://authentik.test/outpost",
}

func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestParseOptionsReadsAdminGroupFromEnv(t *testing.T) {
	o, err := parseOptions(requiredArgs, env(map[string]string{"ADMIN_GROUP": "t3code-admins"}))
	if err != nil {
		t.Fatal(err)
	}
	if o.adminGroup != "t3code-admins" || o.webAddr != ":8082" || o.env.GatewayName != "gateway-internal" {
		t.Errorf("options = %+v", o)
	}
}

func TestParseOptionsFlagOverridesEnv(t *testing.T) {
	o, err := parseOptions(append(requiredArgs, "--admin-group=ops"), env(map[string]string{"ADMIN_GROUP": "t3code-admins"}))
	if err != nil || o.adminGroup != "ops" {
		t.Fatalf("adminGroup = %q, err = %v", o.adminGroup, err)
	}
}

func TestParseOptionsReportsEveryMissingSetting(t *testing.T) {
	_, err := parseOptions(nil, env(nil))
	if err == nil {
		t.Fatal("parse succeeded without required settings")
	}
	for _, want := range []string{"--environment-image", "--environment-nightly-image", "--auth-url", "ADMIN_GROUP"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestParseOptionsRejectsUnknownFlags(t *testing.T) {
	if _, err := parseOptions([]string{"--nope"}, env(nil)); err == nil {
		t.Fatal("unknown flag accepted")
	}
}

func TestSetupRegistersControllerAndWebAdmin(t *testing.T) {
	o, err := parseOptions(requiredArgs, env(map[string]string{"ADMIN_GROUP": "t3code-admins"}))
	if err != nil {
		t.Fatal(err)
	}
	mgr, err := ctrl.NewManager(&rest.Config{Host: "http://127.0.0.1:1"}, ctrl.Options{
		Scheme:  controller.NewScheme(),
		Metrics: metricsserver.Options{BindAddress: "0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := setup(mgr, o); err != nil {
		t.Fatal(err)
	}
}
