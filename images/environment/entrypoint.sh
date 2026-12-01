#!/bin/sh
set -eu

if [ ! -e "$HOME/.bashrc" ]; then
  for f in .bashrc .profile; do
    [ -e "$HOME/$f" ] || cp "/etc/skel/$f" "$HOME/$f"
  done
  cat >>"$HOME/.bashrc" <<'EOF'
eval "$(mise activate bash)"
EOF
fi
mkdir -p "$HOME/src"

# t3 serve never bootstraps a project from its cwd; without one the sidebar and terminal stay unreachable.
seeded="$HOME/.t3/.src-project-seeded"
if [ ! -e "$seeded" ]; then
  if out=$(t3 project add "$HOME/src" --base-dir "$HOME/.t3" 2>&1) \
    || printf '%s' "$out" | grep -q ProjectAlreadyExistsError; then
    touch "$seeded"
  else
    printf '%s\nwarning: could not add %s as a T3 project; retrying on next start\n' "$out" "$HOME/src" >&2
  fi
fi

exec t3 serve --mode web --host 0.0.0.0 --port 3773 --no-browser --base-dir "$HOME/.t3" "$HOME/src"
