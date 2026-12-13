#!/usr/bin/env bash
# Construit textile-erp-serveur_<version>_amd64.deb à partir du dossier dist-linux de la CI.
# Usage : packaging/build-deb-serveur.sh <dossier dist-linux> <version> <sortie.deb>
set -euo pipefail
SRC=$1; VERSION=$2; OUT=$3
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(mktemp -d)
install -d "$ROOT/DEBIAN" "$ROOT/opt/textile-erp" "$ROOT/lib/systemd/system" "$ROOT/etc/cron.d" \
  "$ROOT/usr/share/applications" "$ROOT/usr/share/icons/hicolor/256x256/apps"
install -m 0755 "$SRC/textile-erp-api" "$SRC/textile-erp-tools" "$ROOT/opt/textile-erp/"
for f in backup.sh restore-test.sh update.sh; do install -m 0755 "$SRC/$f" "$ROOT/opt/textile-erp/"; done
install -m 0644 "$SRC/create-database.sql" "$SRC/.env.example" "$ROOT/opt/textile-erp/"
[ -d "$SRC/docs" ] && cp -r "$SRC/docs" "$ROOT/opt/textile-erp/docs"
install -m 0644 "$HERE/serveur/textile-erp-api.service" "$ROOT/lib/systemd/system/"
install -m 0644 "$HERE/serveur/textile-erp.cron" "$ROOT/etc/cron.d/textile-erp"
install -m 0644 "$HERE/serveur/textile-erp-serveur.desktop" "$ROOT/usr/share/applications/"
install -m 0644 "$HERE/poste/textile-erp.png" "$ROOT/usr/share/icons/hicolor/256x256/apps/textile-erp-serveur.png"
for s in preinst postinst prerm postrm; do install -m 0755 "$HERE/serveur/$s" "$ROOT/DEBIAN/"; done
echo /etc/cron.d/textile-erp > "$ROOT/DEBIAN/conffiles"
SIZE=$(du -sk "$ROOT" --exclude=DEBIAN | cut -f1)
cat > "$ROOT/DEBIAN/control" <<EOT
Package: textile-erp-serveur
Version: $VERSION
Section: misc
Priority: optional
Architecture: ${ARCH:-amd64}
Depends: postgresql (>= 14), postgresql-client, adduser, curl, cron
Recommends: gnupg
Installed-Size: $SIZE
Maintainer: Karim BELLOUMI <189566538+belloumi79@users.noreply.github.com>
Homepage: https://github.com/belloumi79/Mini-ERP-textile
Description: Mini-ERP Textile Loi 72 - serveur (API + base PostgreSQL)
 Installe l'API du Mini-ERP Textile comme service, crée la base
 PostgreSQL textile_erp, génère la configuration et le compte
 administrateur, active la sauvegarde quotidienne et ouvre le port
 8080 au réseau local. Fonctionne sans Internet.
EOT
find "$ROOT" -type d -exec chmod 0755 {} +
dpkg-deb --build --root-owner-group "$ROOT" "$OUT"
rm -rf "$ROOT"
