#!/usr/bin/env bash
# OrbitalCode setup script.
#
# Run from inside the repository:
#   ./scripts/setup.sh
#
# Idempotent: safe to run multiple times. Each step checks whether the
# work is already done and skips it.

set -euo pipefail

info() { printf '==> %s\n' "$*"; }
skip() { printf '    already done, skipping: %s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

# --- Locate repo root -------------------------------------------------------

REPO_ROOT="$(git rev-parse --show-toplevel 2>/dev/null)" ||
	die "must be run from inside the orbitalcode repository"
cd "$REPO_ROOT"
info "repository: $REPO_ROOT"

# --- 1. Go toolchain --------------------------------------------------------

info "checking Go toolchain"

command -v go >/dev/null 2>&1 ||
	die "go is not installed; install Go and re-run this script"

REQUIRED_GO="$(awk '/^go /{print $2; exit}' go.mod)"
REQUIRED_GO="${REQUIRED_GO:-1.0.0}"

INSTALLED_GO="$(go version | awk '{print $3}' | sed 's/^go//')"

version_ge() {
	# returns 0 if $1 >= $2 (dotted numeric comparison)
	[ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n1)" = "$2" ]
}

if version_ge "$INSTALLED_GO" "$REQUIRED_GO"; then
	skip "go $INSTALLED_GO (required >= $REQUIRED_GO)"
else
	die "go $INSTALLED_GO is installed but go.mod requires >= $REQUIRED_GO; please upgrade Go and re-run"
fi

# --- 2. Go modules + build --------------------------------------------------

info "downloading Go modules"
go mod download

info "building ./..."
go build ./...

# --- 3. Reference repos -----------------------------------------------------

info "setting up reference repositories"
mkdir -p repos

PI_REPO_DIR="repos/pi"
PI_REPO_URL="https://github.com/earendil-works/pi"

if [ -d "$PI_REPO_DIR/.git" ]; then
	skip "$PI_REPO_DIR already cloned"
else
	info "cloning $PI_REPO_URL into $PI_REPO_DIR"
	git clone "$PI_REPO_URL" "$PI_REPO_DIR"
fi

# NOTE: repos/opencode is intentionally not set up yet.

# --- 4. .env file -----------------------------------------------------------

info "checking .env"

if [ -f .env ]; then
	skip ".env already exists"
else
	info "creating .env from template"
	cat > .env <<'EOF'
GROQ_API_KEY=
# MODEL=openai/gpt-oss-120b
# GROQ_BASE_URL=https://api.groq.com/openai/v1
EOF
	chmod 600 .env
fi

# --- 5. Vet -----------------------------------------------------------------

info "running go vet ./..."
go vet ./...

# --- Done -------------------------------------------------------------------

cat <<'EOF'

Setup complete.

Next steps:
  1. Fill in GROQ_API_KEY (and optionally MODEL / GROQ_BASE_URL) in .env
     — or export them as real environment variables.
  2. Run the agent:  go run ./cmd
EOF
