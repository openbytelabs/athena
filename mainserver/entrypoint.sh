#!/bin/sh
set -eu
mkdir -p "${MAIN_DATA_DIR:-/data}"
exec /app/mainserver "$@"
