#!/usr/bin/env bash
# Sauvegarde quotidienne (serveur Linux). Cron : 0 22 * * * /opt/textile-erp/backup.sh
set -euo pipefail
DB=${DB:-textile_erp}; DB_USER=${DB_USER:-erp_app}
DIR=${DIR:-/srv/backup/textile_erp}; EXTERNAL=${EXTERNAL:-}; KEEP_DAYS=${KEEP_DAYS:-30}
mkdir -p "$DIR"
FILE="$DIR/textile_erp_$(date +%F_%H%M).dump"
pg_dump -h "${PGHOST:-localhost}" -U "$DB_USER" -F c -Z 6 -f "$FILE" "$DB"       # mot de passe : ~/.pgpass
pg_restore --list "$FILE" > /dev/null
if [ -n "$EXTERNAL" ]; then
  : "${ERP_BACKUP_KEY:?ERP_BACKUP_KEY non défini}"
  gpg --batch --yes --pinentry-mode loopback --passphrase "$ERP_BACKUP_KEY" -c -o "$EXTERNAL/$(basename "$FILE").gpg" "$FILE"
fi
find "$DIR" -name '*.dump' -mtime +"$KEEP_DAYS" -delete
echo "Sauvegarde OK : $FILE"
