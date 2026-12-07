package admin

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type Pairing struct {
	ID        string    `json:"id"`
	PairURL   string    `json:"pairUrl"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type ClientInfo struct {
	Label      string `json:"label"`
	DeviceType string `json:"deviceType"`
	OS         string `json:"os"`
	Browser    string `json:"browser"`
	IPAddress  string `json:"ipAddress"`
}

type Session struct {
	ID              string     `json:"sessionId"`
	Method          string     `json:"method"`
	Client          ClientInfo `json:"client"`
	IssuedAt        time.Time  `json:"issuedAt"`
	ExpiresAt       time.Time  `json:"expiresAt"`
	LastConnectedAt *time.Time `json:"lastConnectedAt"`
}

// Name is what T3 Code's own settings call the device.
func (c ClientInfo) Name() string {
	if c.Label != "" {
		return c.Label
	}
	if c.Browser != "" && c.OS != "" {
		return c.Browser + " on " + c.OS
	}
	return cmp.Or(c.Browser, c.OS, "Unknown device")
}

// ExpiresSoon means the device has gone unused for most of its 30 days. T3 Code renews the ones in use.
func (s Session) ExpiresSoon() bool { return time.Until(s.ExpiresAt) < 7*24*time.Hour }

type T3 interface {
	CreatePairing(ctx context.Context) (Pairing, error)
	// ListPairings returns the links that are neither used nor expired.
	ListPairings(ctx context.Context) ([]Pairing, error)
	ListSessions(ctx context.Context) ([]Session, error)
	RevokeSession(ctx context.Context, id string) error
}

// CLI drives the `t3 auth` commands, which read and write the server's auth state in BaseDir directly.
type CLI struct {
	Binary  string
	BaseDir string
	BaseURL string
}

// CreatePairing sets no label, so T3 Code names the device itself.
func (c CLI) CreatePairing(ctx context.Context) (Pairing, error) {
	var p Pairing
	err := c.runJSON(ctx, &p, "pairing", "create", "--base-url", c.BaseURL)
	return p, err
}

func (c CLI) ListPairings(ctx context.Context) ([]Pairing, error) {
	var pairings []Pairing
	err := c.runJSON(ctx, &pairings, "pairing", "list")
	return pairings, err
}

func (c CLI) ListSessions(ctx context.Context) ([]Session, error) {
	var sessions []Session
	err := c.runJSON(ctx, &sessions, "session", "list")
	return sessions, err
}

func (c CLI) RevokeSession(ctx context.Context, id string) error {
	_, err := c.run(ctx, "session", "revoke", id)
	return err
}

func (c CLI) runJSON(ctx context.Context, out any, args ...string) error {
	stdout, err := c.run(ctx, append(args, "--json")...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(stdout, out); err != nil {
		return fmt.Errorf("decode t3 auth %s output: %w", strings.Join(args[:2], " "), err)
	}
	return nil
}

func (c CLI) run(ctx context.Context, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	//nolint:gosec // fixed binary and subcommands; no shell is involved
	cmd := exec.CommandContext(ctx, c.Binary, append(append([]string{"auth"}, args...), "--base-dir", c.BaseDir)...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("t3 auth %s: %w: %s", strings.Join(args[:2], " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}
