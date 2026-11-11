#!/bin/sh
set -eu

data_dir="${MAIN_DATA_DIR:-/data}"
mkdir -p "$data_dir"

if [ -z "${MAIN_ENROLLMENT_KEY:-}" ]; then
    key_file="${MAIN_ENROLLMENT_KEY_FILE:-$data_dir/enrollment.key}"
    if [ ! -s "$key_file" ]; then
        umask 077
        { head -c 32 /dev/urandom | base64 | tr -d '\n'; printf '\n'; } >"$key_file"
        chmod 600 "$key_file"
        echo "mainserver: generated enrollment key at $key_file"
    fi
    export MAIN_ENROLLMENT_KEY_FILE="$key_file"
fi

exec /app/mainserver "$@"
