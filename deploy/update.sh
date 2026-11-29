#!/usr/bin/env bash
# Mise à jour de l'API (Linux) : sauvegarde AVANT, remplacement du binaire, contrôle de santé,
# retour arrière automatique (binaire + base) si l'API ne redémarre pas.
# Usage : sudo ./update.sh /chemin/vers/nouveau/textile-erp-api
set -euo pipefail
NEW=${1:?chemin du nouveau binaire}
DIR=${DIR:-/opt/textile-erp}; DB=${DB:-textile_erp}; DB_USER=${DB_USER:-erp_app}
BACKUP_DIR=${BACKUP_DIR:-/srv/backup/textile_erp}; PORT=${PORT:-8080}
STAMP=$(date +%F_%H%M%S)
mkdir -p "$BACKUP_DIR"
DUMP="$BACKUP_DIR/avant-maj_$STAMP.dump"
echo "1/4 Sauvegarde avant mise à jour : $DUMP"
pg_dump -h localhost -U "$DB_USER" -F c -Z 6 -f "$DUMP" "$DB"
pg_restore --list "$DUMP" > /dev/null
echo "2/4 Remplacement du binaire"
systemctl stop textile-erp-api
cp "$DIR/textile-erp-api" "$DIR/textile-erp-api.prev"
install -m 0755 "$NEW" "$DIR/textile-erp-api"
echo "3/4 Redémarrage (les migrations s'appliquent au démarrage)"
systemctl start textile-erp-api
for i in $(seq 1 30); do
  if curl -fsS "http://localhost:$PORT/api/v1/health" > /dev/null 2>&1; then echo "4/4 OK : mise à jour réussie"; exit 0; fi
  sleep 2
done
echo "ÉCHEC : retour arrière (binaire précédent + restauration de la base)" >&2
systemctl stop textile-erp-api
cp "$DIR/textile-erp-api.prev" "$DIR/textile-erp-api"
pg_restore -h localhost -U "$DB_USER" -d "$DB" --clean --if-exists --no-owner "$DUMP"
systemctl start textile-erp-api
exit 1
