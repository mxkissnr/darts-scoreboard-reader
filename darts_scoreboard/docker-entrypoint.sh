#!/bin/sh
# Runs as root only to give /data to the unprivileged user, then drops to it.
set -eu
if [ -n "$(find /data -not -user darts -print -quit 2>/dev/null)" ]; then
  chown -R darts:darts /data
fi
exec su-exec darts "$@"
