#!/bin/sh
set -eu

backend_dir=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
env_file=${1:-"$backend_dir/.env"}
if [ ! -r "$env_file" ]; then
    printf 'Booking expiry environment file is unreadable: %s\n' "$env_file" >&2
    exit 1
fi
. "$env_file"

: "${INTERNAL_SECRET:?Set INTERNAL_SECRET to the same value used by the API}"
carriage_return=$(printf '\r')
case "$INTERNAL_SECRET" in
    *"$carriage_return"*|*'
'*)
        printf 'The scheduler secret must fit on one line.\n' >&2
        exit 1
        ;;
esac

printf 'X-Internal-Secret: %s\n' "$INTERNAL_SECRET" |
    curl --disable --fail --silent --show-error --connect-timeout 5 --max-time 50 \
        --noproxy '*' --output /dev/null --request POST --header @- \
        "http://127.0.0.1:${APP_PORT:-8081}/api/v1/internal/jobs/expire"
