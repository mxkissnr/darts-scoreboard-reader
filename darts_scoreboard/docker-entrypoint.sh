#!/bin/sh
# Runs as root only to hand the adb key directory to the unprivileged user,
# then drops to it. Ownership changes are limited to /data itself,
# /data/options.json and /data/.android, never follow symlinks (-h) and skip
# hard-linked files, so a link planted under /data cannot make root chown a
# file elsewhere.
set -eu
mkdir -p /data/.android
chown -h darts:darts /data /data/.android
find /data/.android -xdev ! -user darts \( -type d -o \( -type f -links 1 \) \) \
  -exec chown -h darts:darts {} +
# The Supervisor writes the app options as root-only; the app must read them.
find /data -maxdepth 1 -name options.json -type f -links 1 -exec chown -h darts:darts {} +
# Debug captures go to the app's config folder (map addon_config).
if [ -d /config ]; then
  mkdir -p /config/debug
  chown -h darts:darts /config/debug
fi
exec su-exec darts "$@"
