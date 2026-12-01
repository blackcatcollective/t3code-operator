# t3code-operator

Kubernetes operator that provisions per-user [T3 Code](https://t3.codes) environments. Declare a custom resource
for a user and the operator reconciles a complete T3 Code environment for them.

## Usage

```yaml
apiVersion: t3code.tecnobrat.com/v1alpha1
kind: T3Environment
metadata:
  name: alice
spec:
  resources:
    requests:
      cpu: "1"
      memory: 2Gi
```

The environment comes up at `https://alice.t3.example.com`, protected by T3 Code's own pairing. To pair a new browser
or device, open `https://alice.t3.example.com/_admin` (behind forwardAuth) and create a pairing link or scan its QR
code. The
admin page also lists and revokes paired devices, and sets up git: your name and email, GitHub over SSH (it can
generate `~/.ssh/id_ed25519` and shows the public key to add to GitHub) or over HTTPS through `gh`. It writes only
`~/.config/t3code/gitconfig`, which it includes from your global git config. Only the forwardAuth user whose username matches the `T3Environment`
name gets in; set `spec.owner` to allow a different username.

Then sign in to your agents from the T3 Code terminal (`claude auth login`, `codex login`, `gh auth login`); the
credentials persist on the home volume. `spec.suspend: true` stops the pod and keeps the data. Deleting the
`T3Environment` keeps namespace `t3code-env-<name>` and its volume; re-creating it with the same name reuses them.
Delete the namespace to discard the data.

`spec.channel` picks the T3 Code release an environment follows: `latest` (the default) runs the newest stable
release and `nightly` runs the newest nightly build. Renovate bumps each channel's pin in
`images/environment/Dockerfile` as upstream publishes, and the rebuilt image rolls every environment on that channel.
`spec.image` overrides the channel with a specific image.

## Toolchain

This repo uses [mise](https://mise.jdx.dev) to manage tool and runtime versions; `mise.toml` is the source of truth
(kept current by Renovate). With mise activated in your shell the pinned tools are available on `cd`. Run
`mise install` to provision them, then `mise run deps` to download the Go modules.

Before opening a pull request, run `mise run format` to regenerate and format sources, then `mise run check`, which
runs exactly what CI runs: `lint`, `test:coverage`, `build` and `scan`. CI's jobs call the same verbs and pieces from
`tasks.toml`, and its `Check` job passes only when every other job in the `CI` workflow succeeded. For focused work,
run a verb or piece directly, e.g. `mise run lint`, `mise run lint:go` or `mise run test`.

See `AGENTS.md` for repo rules.
