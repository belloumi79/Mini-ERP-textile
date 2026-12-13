#!/usr/bin/env bash
# Construit textile-erp-poste_<version>_amd64.deb à partir du bundle Flutter Linux.
# Usage : packaging/build-deb-poste.sh <build/linux/x64/release/bundle> <version> <sortie.deb>
set -euo pipefail
SRC=$1; VERSION=$2; OUT=$3
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(mktemp -d)
install -d "$ROOT/DEBIAN" "$ROOT/opt/textile-erp-poste" "$ROOT/usr/bin" \
  "$ROOT/usr/share/applications" "$ROOT/usr/share/icons/hicolor/256x256/apps"
cp -r "$SRC"/. "$ROOT/opt/textile-erp-poste/"
ln -s /opt/textile-erp-poste/textile_erp "$ROOT/usr/bin/textile-erp"
install -m 0644 "$HERE/poste/textile-erp.desktop" "$ROOT/usr/share/applications/"
install -m 0644 "$HERE/poste/textile-erp.png" "$ROOT/usr/share/icons/hicolor/256x256/apps/"

# Dépendances : bibliothèques système utilisées par le bundle -> paquets Debian
LIBS=$(find "$ROOT/opt/textile-erp-poste" -type f \( -name textile_erp -o -name '*.so*' \) -exec ldd {} + 2>/dev/null \
  | awk '/=> \//{print $3}' | grep -v "$ROOT" | grep -E '^(/usr)?/lib/(x86_64-linux-gnu|aarch64-linux-gnu)/' | sort -u || true)
PKGS=""
for l in $LIBS; do
  r=$(readlink -f "$l")
  pkg=""
  for cand in "$l" "$r" "/usr${l#/usr}" "${l#/usr}" "/usr${r#/usr}" "${r#/usr}"; do
    pkg=$(dpkg -S "$cand" 2>/dev/null | head -1 | cut -d: -f1) && [ -n "$pkg" ] && break
  done
  [ -n "$pkg" ] && PKGS="$PKGS $pkg"
done
DEPS=$(printf '%s\n' $PKGS | sort -u | grep -v -E '^(libc6|libgcc-s1|libstdc\+\+6)$' \
  | sed -E 's/^(.*)t64$/\1t64 | \1/' | paste -sd, - | sed 's/,/, /g' || true)
echo "Dépendances détectées : $DEPS"
SIZE=$(du -sk "$ROOT" --exclude=DEBIAN | cut -f1)
cat > "$ROOT/DEBIAN/control" <<EOT
Package: textile-erp-poste
Version: $VERSION
Section: misc
Priority: optional
Architecture: ${ARCH:-amd64}
Depends: libc6, libstdc++6${DEPS:+, $DEPS}
Replaces: textile-erp-serveur (<< 0.4.10)
Breaks: textile-erp-serveur (<< 0.4.10)
Installed-Size: $SIZE
Maintainer: Karim BELLOUMI <189566538+belloumi79@users.noreply.github.com>
Homepage: https://github.com/belloumi79/Mini-ERP-textile
Description: Mini-ERP Textile Loi 72 - poste de travail
 Application de bureau du Mini-ERP Textile (magasin, coupe, atelier,
 expéditions, apurement). Se connecte au serveur de l'usine sur le
 réseau local. Ajoute « Mini-ERP Textile » au menu des applications.
EOT
find "$ROOT" -type d -exec chmod 0755 {} +
dpkg-deb --build --root-owner-group "$ROOT" "$OUT"
rm -rf "$ROOT"
