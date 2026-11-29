#!/usr/bin/env bash
# Installe l'API comme service systemd (Ubuntu / Debian). À lancer avec sudo depuis le dossier
# qui contient textile-erp-api, .env et textile-erp-api.service.
set -euo pipefail
DIR=/opt/textile-erp
id textile-erp >/dev/null 2>&1 || useradd --system --home "$DIR" --shell /usr/sbin/nologin textile-erp
install -d -o textile-erp -g textile-erp "$DIR"
install -m 0755 textile-erp-api "$DIR/textile-erp-api"
[ -f "$DIR/.env" ] || install -m 0600 -o textile-erp -g textile-erp .env "$DIR/.env"
install -m 0644 textile-erp-api.service /etc/systemd/system/textile-erp-api.service
systemctl daemon-reload
systemctl enable --now textile-erp-api
# Pare-feu : port 8080 ouvert au réseau local seulement (adapter le sous-réseau)
if command -v ufw >/dev/null; then ufw allow from "${LAN:-192.168.0.0/16}" to any port 8080 proto tcp; fi
sleep 2
curl -fsS http://localhost:8080/api/v1/health && echo && echo "Service installé."
