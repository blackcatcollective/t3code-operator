package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"
)

type Config struct {
	Owner      string
	UserHeader string
	BaseURL    string
	BasePath   string
	Listen     string
	BaseDir    string
	Home       string
	// ManageGit offers the git settings page.
	ManageGit bool
}

func ConfigFromEnv(getenv func(string) string) (Config, error) {
	cfg := Config{
		Owner:      getenv("T3CODE_ADMIN_OWNER"),
		UserHeader: getenv("T3CODE_ADMIN_USER_HEADER"),
		BaseURL:    getenv("T3CODE_ADMIN_BASE_URL"),
		BasePath:   getenv("T3CODE_ADMIN_BASE_PATH"),
		Listen:     getenv("T3CODE_ADMIN_LISTEN"),
		BaseDir:    getenv("T3CODE_ADMIN_T3_BASE_DIR"),
		Home:       getenv("HOME"),
		ManageGit:  getenv("T3CODE_ADMIN_MANAGE_GIT") != "false",
	}
	var errs []error
	for _, required := range []struct{ name, value string }{
		{"T3CODE_ADMIN_OWNER", cfg.Owner},
		{"T3CODE_ADMIN_USER_HEADER", cfg.UserHeader},
		{"T3CODE_ADMIN_BASE_URL", cfg.BaseURL},
		{"T3CODE_ADMIN_BASE_PATH", cfg.BasePath},
		{"T3CODE_ADMIN_LISTEN", cfg.Listen},
		{"T3CODE_ADMIN_T3_BASE_DIR", cfg.BaseDir},
		{"HOME", cfg.Home},
	} {
		if required.value == "" {
			errs = append(errs, fmt.Errorf("%s is required", required.name))
		}
	}
	return cfg, errors.Join(errs...)
}

// Host is the environment's hostname.
func (c Config) Host() string {
	if u, err := url.Parse(c.BaseURL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return "t3code"
}

// KeyComment labels generated SSH keys so they are recognizable in GitHub's key list.
func (c Config) KeyComment() string { return c.Owner + "@" + c.Host() }

func Run(ctx context.Context, ln net.Listener, cfg Config, t3 T3, git Git, log *slog.Logger) error {
	server := &Server{Owner: cfg.Owner, UserHeader: cfg.UserHeader, BasePath: cfg.BasePath, Host: cfg.Host(), T3: t3, Log: log}
	if cfg.ManageGit {
		server.Git = git
	}
	srv := &http.Server{Handler: server.Handler(), ReadHeaderTimeout: 10 * time.Second}

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	log.Info("admin server listening", "addr", ln.Addr().String(), "basePath", cfg.BasePath)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
