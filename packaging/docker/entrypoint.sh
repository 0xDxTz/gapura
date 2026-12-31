#!/bin/sh
# Gapura leaves its games running when it ends, and a container that ends takes
# them along at once. So this stops them properly in between: every shim turns
# SIGTERM into the stop command of its game and waits until the world is saved.
set -u

gapura "$@" &
main=$!
trap 'kill -TERM "$main" 2>/dev/null' TERM INT
wait "$main"
code=$?
# A signal ends the first wait early; the program itself needs a moment more.
while kill -0 "$main" 2>/dev/null; do
	wait "$main"
	code=$?
done

shims() { pgrep -f '^/opt/gapura/gapura shim ' >/dev/null; }
if shims; then
	echo "Stopping the games. Docker waits for that as long as stop_grace_period says."
	pkill -TERM -f '^/opt/gapura/gapura shim '
	while shims; do sleep 0.2; done
fi
exit "$code"
