#!/usr/bin/env bash
# Prove the released schema plus the migrations is schema.sql. Needs `just db`.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

if ! git rev-parse -q --verify refs/tags/released >/dev/null; then
    exit 0
fi
if git diff --quiet released -- schema.sql internal/postgres; then
    exit 0
fi

baseline=$(mktemp)
trap 'rm -f "$baseline"' EXIT
git show released:schema.sql > "$baseline"
if EMAILAUTHN_BASELINE_SCHEMA="$baseline" go test -count=1 -tags integration -run '^TestMigrationsReachSchema$' ./internal/postgres/; then
    exit 0
fi
echo "check-schema: the released schema plus the migrations is not schema.sql. A schema change after the first release is a migration."
exit 1
