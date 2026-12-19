#!/bin/sh
# container-entrypoint.sh — Hands /config to the app's user, sets the umask the shared media tree needs, drops root
# and starts Reel. /data (the media tree shared with SABnzbd) is never chowned: it belongs to the shared account
# (Yard's yardshare), which PUID/PGID name.
set -eu

DATA_DIR="${DATA_DIR:-/config}"
PUID="${PUID:-10001}"
PGID="${PGID:-10001}"
umask "${UMASK:-002}"

mkdir -p "$DATA_DIR"

if [ "$(id -u)" = "0" ]; then
  find "$DATA_DIR" \( ! -user "$PUID" -o ! -group "$PGID" \) -exec chown -h "$PUID:$PGID" {} +
  exec su-exec "$PUID:$PGID" /app/entrypoint.sh "$@"
fi

if [ ! -w "$DATA_DIR" ]; then
  echo "Reel cannot write to $DATA_DIR. Make it writable by $PUID:$PGID and restart." >&2
  exit 1
fi

if [ -d /data/media ] && [ ! -w /data/media ]; then
  echo "Reel cannot write to /data/media as $PUID:$PGID; imports and renames will fail until it can." >&2
fi

exec /app/reel "$@"
