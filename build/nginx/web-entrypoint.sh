#!/usr/bin/env bash
set -e

yarn install

BABEL_ENV=hot yarn dev-server --host 127.0.0.1 --port 8081 --keep-public-path &
webpack_pid=$!
nginx -g 'daemon off;' &
nginx_pid=$!

cleanup() {
    kill "$webpack_pid" "$nginx_pid" 2>/dev/null || true
    wait "$webpack_pid" "$nginx_pid" 2>/dev/null || true
}
trap cleanup EXIT
trap 'exit 0' INT TERM

if wait -n "$webpack_pid" "$nginx_pid"; then
    echo "A web process exited unexpectedly" >&2
    exit 1
else
    exit $?
fi
