#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

buf lint

if ! git rev-parse -q --verify refs/tags/released >/dev/null; then
    echo "check-proto: no released tag; lint only"
    exit 0
fi
if git diff --quiet released -- proto; then
    exit 0
fi

paths=()
if [ "${ALLOW_INTERNAL_BREAK:-}" = "1" ]; then
    paths=(--path proto/emailauthn/v1 --path proto/emailauthn/admin/v1 --path proto/emailauthn/license/v1)
    echo "check-proto: ALLOW_INTERNAL_BREAK=1, checking emailauthn.v1, emailauthn.admin.v1, and emailauthn.license.v1 only"
fi
if buf breaking --against '.git#tag=released' "${paths[@]}"; then
    exit 0
fi
echo "check-proto: proto/ breaks a released client or an issued license. emailauthn.v1, emailauthn.admin.v1, and emailauthn.license.v1 are additive forever: add beside, deprecate, never remove."
echo "check-proto: a break confined to dashboard.v1 or hosted.v1 ships with its own frontend; rerun with ALLOW_INTERNAL_BREAK=1."
exit 1
