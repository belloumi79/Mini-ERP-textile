# Mini-ERP Textile — Loi 72

Mini-ERP pour les entreprises de confection **totalement exportatrices (régime Loi 72, Tunisie)** :
référentiels articles/tailles/coloris, nomenclatures, rouleaux de tissu, traçabilité douanière
(admission temporaire / DUM), coupe, suivi d'atelier, expéditions export et apurement.

Fonctionne sur le **réseau local de l'usine**, sans Internet. 100 % outils gratuits / open source.

```
Flutter (Windows/Linux/Android) ──REST/JSON──▶ textile-erp-api.exe (Go, Gin, pgx) ──▶ PostgreSQL 16
                    http://<ip-serveur>:8080/api/v1
```

## État d'avancement

| Phase | Contenu | État |
|---|---|---|
| 1 — Socle | Schéma PostgreSQL complet (5 modules), API Go, JWT + rotation, RBAC, audit automatique, référentiels, client Flutter | ✅ v0.1 |
| 2 — Stocks & traçabilité | Bons d'entrée validés en stock, rouleaux (déclaré / mesuré, bain, laize), sorties coupe/atelier, retours avec consommation, transferts, chutes, FIFO par dossier DUM, inventaires avec écarts, apurement v2 | ✅ v0.2 |
| 3 — Production & expédition | Commandes par grille et besoins matière (BOM + pertes), ordres de coupe (placement, plis, rendement, bouts de rouleau, paquets), saisie atelier par paquet (douchette), contrôle qualité / rebuts, colisage automatique, expédition avec imputation FIFO sur les dossiers AT, liste de colisage CSV | ✅ v0.3 |
| 4 — Recette, déploiement, formation | Outil `textile-erp-tools` (données de démo, mesure de latence), service systemd + NSSM, mise à jour avec sauvegarde préalable et retour arrière, test de restauration, cahier de recette, guides par rôle | ✅ v0.4 (outillage) — recette sur site à faire |

## Structure

```
server/            API Go (un seul binaire, migrations SQL embarquées)
  cmd/api/         point d'entrée
  internal/        config, db (pool, migrations, transactions auditées), auth, api (routes)
  migrations/      0001_init.up.sql : schéma complet
client/            application Flutter (lib/ + tests ; projets Windows/Android générés par la CI)
deploy/            création de la base, service Windows (NSSM), sauvegarde & test de restauration
docs/api.md        liste des points d'accès
```

## Télécharger

Chaque push sur `main` publie la release **latest** :
`textile-erp-api-windows.zip` (serveur), `textile-erp-windows.zip` (postes bureau), `textile-erp-android.apk` (tablettes),
`textile-erp-serveur_amd64.deb` (serveur Ubuntu/Debian) et `textile-erp-poste_amd64.deb` (postes Ubuntu/Debian).

## Installation en double-clic (Ubuntu / Debian, recommandé)

1. **Serveur** : double-cliquer sur `textile-erp-serveur_amd64.deb` (ou `sudo apt install ./textile-erp-serveur_amd64.deb`).
   Le paquet installe PostgreSQL, crée la base `textile_erp` et l'utilisateur `erp_app` avec un mot de passe aléatoire,
   génère `/etc/textile-erp/textile-erp.env` (secret JWT aléatoire), démarre le service `textile-erp-api`,
   ouvre le port 8080 au réseau local (ufw) et planifie la sauvegarde quotidienne à 22:00 (`/var/backups/textile-erp`).
   L'adresse du serveur et le mot de passe `admin` sont dans `/opt/textile-erp/premier-acces.txt`
   (lanceur « Mini-ERP Textile – Serveur (premier accès) » dans le menu).
2. **Postes** : double-cliquer sur `textile-erp-poste_amd64.deb`. « Mini-ERP Textile » apparaît dans le menu des applications.
3. **Mise à jour** : installer le nouveau `.deb` par-dessus. Une sauvegarde `avant-maj_*.dump` est faite avant.
4. **Désinstallation** : la base et les sauvegardes ne sont jamais supprimées (justificatifs douaniers).

Paquets testés pour Ubuntu 24.04 LTS (64 bits). Le paquet serveur fonctionne aussi sur Ubuntu 22.04 et Debian 12/13 ; le paquet poste demande Ubuntu 24.04 ou plus récent.

## Installation du serveur (Windows Server)

1. Installer **PostgreSQL 16** (installeur EDB, gratuit). Fixer l'IP du serveur.
2. Créer la base : `psql -U postgres -f create-database.sql` (changer le mot de passe dans le fichier).
3. Dézipper `textile-erp-api-windows.zip` dans `C:\TextileERP\`, copier `.env.example` en `.env`, renseigner
   `DATABASE_URL`, `JWT_SECRET` (32+ caractères aléatoires) et `ADMIN_PASSWORD` (premier démarrage).
4. Lancer `textile-erp-api.exe` une fois : les migrations s'appliquent et le compte `admin` est créé.
   Vérifier `http://localhost:8080/api/v1/health`.
5. Installer en service : télécharger `nssm.exe` (nssm.cc) dans le même dossier puis, en administrateur,
   `powershell -ExecutionPolicy Bypass -File install-service.ps1`. Retirer ensuite `ADMIN_PASSWORD` du `.env`.
6. **Sauvegardes** : planifier `backup.ps1` chaque jour (Planificateur de tâches) et `restore-test.ps1` chaque mois.
   Toujours lancer `backup.ps1` avant une mise à jour de l'exe.

Sous Linux : même principe avec `textile-erp-api-linux.tar.gz`, un service systemd et `backup.sh` en cron.

## Postes clients

Installer le client, ouvrir **Serveur** sur l'écran de connexion et saisir `http://<ip-serveur>:8080`.
En cas de coupure du LAN, un bandeau rouge s'affiche ; les enregistrements faits pendant la coupure sont
gardés en mémoire et renvoyés automatiquement au retour du réseau.

## Magasin (Phase 2) en bref

1. **Bon d'entrée** (brouillon) → lignes → pour un tissu suivi au rouleau, saisir chaque rouleau (n°, bain, laize, métrage déclaré et mesuré).
2. **Valider** : un mouvement d'entrée par rouleau (métrage mesuré, sinon déclaré) rattaché au dossier AT/DUM du bon ; alertes si écart > 1 % par rouleau ou > 2 % par ligne. Le bon devient non modifiable.
3. **Bon de sortie** vers la coupe : un rouleau part entier ; les fournitures sont prélevées en **FIFO par dossier douanier** (le plus ancien d'abord). Stock négatif impossible.
4. **Retour** : on saisit le métrage rendu ; la différence est enregistrée en **consommation** (base de l'apurement).
5. **Inventaire** : initialiser (stock théorique par rouleau et par lot), compter, valider : les écarts deviennent des ajustements tracés.
6. **Apurement** : par dossier et matière — importé, reçu, consommé, en stock, chutes déclarées, reliquat.

Les mouvements de stock ne se modifient ni ne se suppriment jamais : on corrige par une nouvelle écriture.

## Production & expédition (Phase 3) en bref

1. **Commande client** : saisie en grille coloris × tailles, puis *Besoins matière* (nomenclature × quantités × (1 + taux de perte)) comparés au stock. *Confirmer* verrouille les lignes.
2. **Ordre de coupe** : article, coloris, tissu, longueur du placement, plis, surlongueur par pli. *Reprendre les quantités de la commande* propose le reste à couper par taille et le ratio par pli.
3. **Lancer la coupe** : choix des rouleaux (triés par bain ; alerte si plusieurs bains dans le matelas) → sortie vers la salle de coupe.
4. **Terminer la coupe** : par rouleau, métrage rendu et bout de rouleau (chute) ; le reste est consommé et imputé au dossier douanier du rouleau. Pièces coupées par taille → **paquets** `OC-xxx-001`… Rendement : théorique (placement × plis), consommé, efficience, mètres par pièce.
5. **Atelier** : écran tablette, on choisit l'étape et on scanne le paquet (entrée chaîne, sortie chaîne, finition, contrôle OK, retouche, rebut). Une étape ne peut jamais dépasser la précédente.
6. **Expédition** : *Colisage* crée les cartons (poids au prorata pour le dernier) ; *Valider le colisage* vérifie les pièces contrôlées OK disponibles ; *Expédier* exige la déclaration d'export et impute la matière incorporée (nomenclature, consommation nette) sur les dossiers AT en FIFO. Liste de colisage : `GET /shipments/:id/packing-list?format=csv` (Excel).
7. **Apurement** : importé, reçu, consommé, en stock, **exporté**, chutes déclarées, **reliquat** = importé − exporté − chutes, et **écart de consommation** = consommé − exporté − chutes (positif = perte à justifier).

## Recette et formation (Phase 4)

- `textile-erp-tools seed -url http://serveur:8080 -password …` : base de démonstration (20 articles, ~340 rouleaux, coupe, atelier, 2 expéditions) — **jamais sur la base de production**.
- `textile-erp-tools bench -url http://serveur:8080 -clients 20 -duration 60s` : mesure p50 / p95 par écran et verdict sur l'exigence < 500 ms.
- `docs/recette.md` : cahier de recette (cas par module, à signer avant la mise en production).
- `docs/formation/` : guides magasinier, chef de production, transit, direction, administrateur.
- `deploy/` : `install-service.ps1` / `install-service.sh` + `textile-erp-api.service`, `backup.*`, `restore-test.*`, `update.ps1` / `update.sh` (sauvegarde avant mise à jour, contrôle de santé, retour arrière automatique).

## Rôles

| Rôle | Peut modifier |
|---|---|
| ADMIN (Admin IT) | tout, utilisateurs |
| DIRECTION | tous les référentiels, journal d'audit |
| CHEF_PRODUCTION | articles, grilles, coloris, BOM, matières, chaînes, sorties / retours de coupe, ordres de coupe, saisie atelier |
| MAGASINIER | matières, fournisseurs, dépôts, bons d'entrée, rouleaux, sorties, inventaires |
| TRANSIT | fournisseurs, dossiers douane (AT / DUM), déclarations de chutes, expéditions (colisage, expédition) |

Tous les rôles connectés peuvent consulter les référentiels. Chaque création / modification / suppression
est journalisée par PostgreSQL (`audit_log`, en ajout seul, avec l'utilisateur et l'avant/après).

## Développement

```bash
cd server
TEST_DATABASE_URL=postgres://postgres@localhost:5432/textile_test?sslmode=disable go test ./...   # base JETABLE
DATABASE_URL=... JWT_SECRET=... ADMIN_PASSWORD=... go run ./cmd/api

cd client
flutter create --platforms=windows,linux,android --project-name textile_erp .   # première fois
flutter run -d windows
```
