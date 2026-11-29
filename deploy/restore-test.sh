#!/usr/bin/env bash
# Test de restauration (mensuel, cron : 0 23 1 * *) : restaure la dernière sauvegarde dans une base
# temporaire, contrôle quelques tables clés, puis supprime la base. Code retour ≠ 0 si échec.
set -euo pipefail
DIR=${DIR:-/srv/backup/textile_erp}; PGUSER_ADMIN=${PGUSER_ADMIN:-postgres}
LAST=$(ls -t "$DIR"/*.dump | head -1)
[ -n "$LAST" ] || { echo "aucune sauvegarde" >&2; exit 1; }
dropdb -h localhost -U "$PGUSER_ADMIN" --if-exists textile_restore_test
createdb -h localhost -U "$PGUSER_ADMIN" textile_restore_test
pg_restore -h localhost -U "$PGUSER_ADMIN" -d textile_restore_test --no-owner --exit-on-error "$LAST"
psql -h localhost -U "$PGUSER_ADMIN" -d textile_restore_test -Atc "
  SELECT 'articles', count(*) FROM articles UNION ALL
  SELECT 'rouleaux', count(*) FROM fabric_rolls UNION ALL
  SELECT 'mouvements', count(*) FROM stock_movements UNION ALL
  SELECT 'journal audit', count(*) FROM audit_log UNION ALL
  SELECT 'migrations', count(*) FROM schema_migrations"
dropdb -h localhost -U "$PGUSER_ADMIN" textile_restore_test
echo "Restauration OK depuis $(basename "$LAST")"
