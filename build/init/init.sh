#!/bin/sh
# Redirects traffic for the app's port to Vache. Uses the same variables as Vache.
set -eu

from="${PROXY_UPSTREAM_PORT:-8000}"
to="${SERVER_PORT:-8080}"

for port in "$from" "$to"; do
	case "$port" in
		'' | *[!0-9]*) echo "invalid port: '$port'" >&2; exit 1 ;;
	esac
	if [ "$port" -lt 1 ] || [ "$port" -gt 65535 ]; then
		echo "invalid port: '$port'" >&2
		exit 1
	fi
done
if [ "$from" -eq "$to" ]; then
	echo "PROXY_UPSTREAM_PORT and SERVER_PORT must differ" >&2
	exit 1
fi

redirect() {
	set -- "$1" PREROUTING ${INTERFACE:+-i "$INTERFACE"} -p tcp --dport "$from" -j REDIRECT --to-ports "$to"
	cmd="$1"
	shift
	"$cmd" -t nat -C "$@" 2>/dev/null || "$cmd" -t nat -A "$@"
}

redirect iptables
if ip6tables -t nat -L >/dev/null 2>&1; then
	redirect ip6tables
fi

echo "redirecting port $from to $to on ${INTERFACE:-all interfaces}"
