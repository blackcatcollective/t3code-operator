package main

import (
	"errors"
	"flag"
	"log/slog"
	"os"

	"github.com/go-logr/logr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/tecnobrat/t3code-operator/internal/controller"
	"github.com/tecnobrat/t3code-operator/internal/environment"
	"github.com/tecnobrat/t3code-operator/internal/webadmin"
)

type options struct {
	env         environment.Config
	metricsAddr string
	probeAddr   string
	webAddr     string
	adminGroup  string
	zap         zap.Options
}

func parseOptions(args []string, getenv func(string) string) (options, error) {
	var o options
	fs := flag.NewFlagSet("t3code-operator", flag.ContinueOnError)
	fs.StringVar(&o.env.DefaultImage, "environment-image", "", "Environment image for the latest channel")
	fs.StringVar(&o.env.NightlyImage, "environment-nightly-image", "", "Environment image for the nightly channel")
	fs.StringVar(&o.env.HostnameSuffix, "hostname-suffix", "", "Appended to the environment name to form its hostname, e.g. .t3.example.com")
	fs.StringVar(&o.env.GatewayName, "gateway-name", "", "Gateway that environment HTTPRoutes attach to")
	fs.StringVar(&o.env.GatewayNamespace, "gateway-namespace", "", "Namespace of that Gateway")
	fs.StringVar(&o.env.AuthURL, "auth-url", "", "Traefik forwardAuth address (Authentik outpost endpoint)")
	fs.StringVar(&o.env.IngressNamespace, "ingress-namespace", "", "Namespace of the gateway data plane, the only one allowed to reach environment pods (default --gateway-namespace)")
	fs.StringVar(&o.env.ImagePullSecret, "image-pull-secret", "", "Optional pull secret name for environment pods")
	fs.StringVar(&o.metricsAddr, "metrics-bind-address", ":8080", "Metrics endpoint address")
	fs.StringVar(&o.probeAddr, "health-probe-bind-address", ":8081", "Health probe endpoint address")
	fs.StringVar(&o.webAddr, "web-bind-address", ":8082", "Web admin address")
	fs.StringVar(&o.adminGroup, "admin-group", getenv("ADMIN_GROUP"), "Authentik group allowed into the web admin (env ADMIN_GROUP)")
	o.zap.BindFlags(fs)
	if err := fs.Parse(args); err != nil {
		return o, err
	}

	errs := []error{o.env.Validate()}
	if o.adminGroup == "" {
		errs = append(errs, errors.New("--admin-group or ADMIN_GROUP is required"))
	}
	return o, errors.Join(errs...)
}

func setup(mgr manager.Manager, o options) error {
	reconciler := &controller.T3EnvironmentReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme(), Config: o.env}
	if err := reconciler.SetupWithManager(mgr); err != nil {
		return err
	}
	// Uncached so the page a write redirects to already shows that write.
	apiClient, err := client.New(mgr.GetConfig(), client.Options{Scheme: mgr.GetScheme(), Mapper: mgr.GetRESTMapper()})
	if err != nil {
		return err
	}
	if err := mgr.Add(&webadmin.Server{
		Addr:       o.webAddr,
		Client:     apiClient,
		AdminGroup: o.adminGroup,
		Log:        slog.New(logr.ToSlogHandler(ctrl.Log.WithName("webadmin"))),
	}); err != nil {
		return err
	}
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		return err
	}
	return mgr.AddReadyzCheck("readyz", healthz.Ping)
}

func main() {
	o, err := parseOptions(os.Args[1:], os.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(0)
	}
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&o.zap)))
	log := ctrl.Log.WithName("setup")
	if err != nil {
		log.Error(err, "invalid configuration")
		os.Exit(1)
	}

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 controller.NewScheme(),
		Metrics:                metricsserver.Options{BindAddress: o.metricsAddr},
		HealthProbeBindAddress: o.probeAddr,
	})
	if err != nil {
		log.Error(err, "unable to create manager")
		os.Exit(1)
	}
	if err := setup(mgr, o); err != nil {
		log.Error(err, "unable to set up manager")
		os.Exit(1)
	}
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		log.Error(err, "manager exited")
		os.Exit(1)
	}
}
