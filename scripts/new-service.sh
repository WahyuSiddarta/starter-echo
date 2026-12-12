#!/usr/bin/env bash
# Create a new service from this starter.
#
# Usage: scripts/new-service.sh <target-dir> <module-path>
# Example: scripts/new-service.sh ../billing github.com/acme/billing
set -euo pipefail

old_module="starter-echo"

if [[ $# -ne 2 ]]; then
	echo "usage: $0 <target-dir> <module-path>" >&2
	exit 2
fi
target=$1
module=${2%/}
name=${module##*/}

if [[ ! $module =~ ^[A-Za-z0-9._~/-]+$ ]]; then
	echo "error: module path '$module' contains unsupported characters" >&2
	exit 1
fi
if [[ ! $name =~ ^[a-z0-9][a-z0-9._-]*$ ]]; then
	echo "error: the last part of the module path ('$name') must be lowercase letters, digits, '.', '_' or '-'" >&2
	exit 1
fi
if [[ -e $target && -n $(ls -A "$target") ]]; then
	echo "error: $target already exists and is not empty" >&2
	exit 1
fi
for tool in git perl openssl; do
	command -v "$tool" >/dev/null || { echo "error: $tool is required" >&2; exit 1; }
done

source_dir=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$target"
target=$(cd "$target" && pwd)

# Copy tracked and untracked files, skipping ignored ones such as .env and build output.
(
	cd "$source_dir"
	git ls-files -z --cached --others --exclude-standard |
		while IFS= read -r -d '' file; do
			[[ -f $file ]] && printf '%s\0' "$file"
		done |
		tar --null -T - -cf - |
		tar -xf - -C "$target"
)
cd "$target"
rm -f scripts/new-service.sh
rmdir scripts 2>/dev/null || true

# Rename the module, imports, binary, JWT issuer and audience, and README title.
export OLD="$old_module" MODULE="$module" NAME="$name"
find . -type f \( -name '*.go' -o -name '*.md' -o -name 'go.mod' -o -name '.gitignore' -o -name '*.toml' \) -print0 |
	xargs -0 perl -pi -e 's{\Q$ENV{OLD}\E/}{$ENV{MODULE}/}g; s{\Q$ENV{OLD}\E}{$ENV{NAME}}g'
perl -pi -e 's{^module .*}{module $ENV{MODULE}}' go.mod

# Remove starter-only documentation.
perl -0pi -e 's{^## Start a new repository\n.*?(?=^## )}{}ms' README.md
perl -0pi -e 's{^## Start a new service\n.*?(?=^## )}{}ms' AGENTS.md
perl -pi -e 's{^This repository is the starter for new Go HTTP services using Echo v5\.}{This repository is the $ENV{NAME} service, a Go HTTP service using Echo v5.}' AGENTS.md
perl -pi -e 's{^A minimal HTTP service using}{TODO: describe what $ENV{NAME} does. A Go HTTP service using}' README.md

# Write the local .env from .env.example, with fresh secrets for this service.
# Auth stays off until DATABASE_URL is set.
perl -pi -e 's{^(# DATABASE_URL=.*/)starter$}{$1$ENV{NAME}}' .env.example
export JWT_SECRET_VALUE=$(openssl rand -hex 32) PEPPER_VALUE=$(openssl rand -hex 32)
perl -pe '
	s{^# JWT_SECRET=$}{# JWT_SECRET=$ENV{JWT_SECRET_VALUE}};
	s{^# PASSWORD_PEPPER=$}{# PASSWORD_PEPPER=$ENV{PEPPER_VALUE}};
' .env.example >.env
chmod 600 .env

if command -v gofmt >/dev/null; then
	gofmt -w .
fi
git init -q -b main

if grep -rIl --exclude-dir=.git "$old_module" . >/dev/null; then
	echo "warning: '$old_module' still appears in:" >&2
	grep -rIl --exclude-dir=.git "$old_module" . >&2
fi

cat <<EOF
Created $name at $target
Module: $module

Next steps:
  cd $target
  # set TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_ID in .env; the service needs them to start
  # describe the service at the top of README.md, then review the files
  git add -A && git commit -m "Initial commit from starter"
  git remote add origin <url>
EOF
