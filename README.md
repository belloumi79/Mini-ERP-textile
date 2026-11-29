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
| 3 — Production & export | Ordres de coupe, suivi atelier, colisages, apurement (tables + vue `v_customs_clearance` prêtes) | ⏳ |
| 4 — Recette & déploiement | Données réelles, formation | ⏳ |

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
`textile-erp-api-windows.zip` (serveur), `textile-erp-windows.zip` (postes bureau), `textile-erp-android.apk` (tablettes).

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

## Rôles

| Rôle | Peut modifier |
|---|---|
| ADMIN (Admin IT) | tout, utilisateurs |
| DIRECTION | tous les référentiels, journal d'audit |
| CHEF_PRODUCTION | articles, grilles, coloris, BOM, matières, chaînes, sorties / retours de coupe |
| MAGASINIER | matières, fournisseurs, dépôts, bons d'entrée, rouleaux, sorties, inventaires |
| TRANSIT | fournisseurs, dossiers douane (AT / DUM), déclarations de chutes |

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
