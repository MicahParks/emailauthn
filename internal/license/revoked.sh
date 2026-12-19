#!/usr/bin/env bash
# revoked.sh sync|check <site>: copy the revoked license IDs the store lists at <site>/revoked.txt
# over revoked.txt beside this script, or refuse unless it already holds exactly those.
set -euo pipefail
cd "$(dirname "$0")"
action="$1"
url="$2/revoked.txt"
refuse() {
    echo "revoked.txt: $*" >&2
    exit 1
}
ids() { grep . | LC_ALL=C sort -u || true; }

if ! list="$(curl -fsS --max-time 30 "$url")"; then
    if [ "$action" = check ] && [ "${PUBLISH_WITHOUT_STORE:-}" = 1 ]; then
        echo "revoked.txt: PUBLISH_WITHOUT_STORE=1, so this build carries the list as committed, $(ids <revoked.txt | wc -l) revoked"
        exit 0
    fi
    refuse "$url did not answer, so a key revoked since the last sync could be missing. Only while no store has been deployed: PUBLISH_WITHOUT_STORE=1."
fi
if [ -n "$list" ] && grep -qvE '^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$' <<<"$list"; then
    refuse "$url holds a line that is not a UUIDv7"
fi
dropped="$(LC_ALL=C comm -23 <(ids <revoked.txt) <(ids <<<"$list"))"
if [ -n "$dropped" ]; then
    refuse "$url lacks IDs a build already refuses, and a revocation is never undone:"$'\n'"$dropped"
fi
added="$(LC_ALL=C comm -13 <(ids <revoked.txt) <(ids <<<"$list"))"

case "$action" in
sync)
    ids <<<"$list" >revoked.txt
    echo "revoked.txt: $(ids <revoked.txt | wc -l) revoked, from $url"
    ;;
check)
    if [ -n "$added" ]; then
        refuse "$url revokes IDs it lacks; run \`just sync-revoked\` and commit it:"$'\n'"$added"
    fi
    ;;
*)
    refuse "$action is neither sync nor check"
    ;;
esac
