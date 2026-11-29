# API REST — `/api/v1`

Authentification : `Authorization: Bearer <access_token>` (15 min). Réponses d'erreur :
`{"error": "code", "message": "texte en français", "detail": "..."}`.

## Session
| Méthode | Chemin | Rôle | Description |
|---|---|---|---|
| GET | /health | — | état API + base |
| POST | /auth/login | — | `{username, password}` → `access_token`, `refresh_token`, `user` (5 échecs / 10 min ⇒ 429) |
| POST | /auth/refresh | — | `{refresh_token}` → nouvelle paire (rotation ; réutilisation ⇒ toute la session révoquée) |
| POST | /auth/logout | connecté | `{refresh_token}` |
| GET | /auth/me | connecté | profil |
| POST | /auth/change-password | connecté | `{current_password, new_password}` |

## Administration
| GET/POST | /users | ADMIN | liste / création `{username, full_name, role, password}` |
| PATCH | /users/:id | ADMIN | `{full_name?, role?, active?}` |
| POST | /users/:id/reset-password | ADMIN | `{password}` |
| GET | /audit | ADMIN, DIRECTION | `?table=&record_id=&user_id=&from=&to=&limit=&offset=` |

## Référentiels (CRUD générique)
`GET /x?q=&<filtre>=&limit=&offset=` → `{items, total}` · `GET /x/:id` · `POST /x` · `PATCH /x/:id` (partiel) · `DELETE /x/:id`

| Ressource | Filtres | Écriture |
|---|---|---|
| size-grids | — | DIRECTION, CHEF_PRODUCTION |
| size-grid-items | grid_id | idem |
| colors, article-families | — | idem |
| seasons | — | DIRECTION |
| customers (donneurs d'ordre) | active | DIRECTION |
| suppliers | kind, active | DIRECTION, MAGASINIER, TRANSIT |
| materials | category, default_supplier_id, active | DIRECTION, MAGASINIER, CHEF_PRODUCTION |
| warehouses | kind | DIRECTION, MAGASINIER |
| workstations | kind | DIRECTION, CHEF_PRODUCTION |
| articles | customer_id, season_id, family_id, size_grid_id, active | DIRECTION, CHEF_PRODUCTION |
| article-colors | article_id, color_id | idem |
| article-variants | article_id, color_id, size_item_id, active | idem |
| bom-lines | article_id, material_id, color_id | idem |
| customs-files | supplier_id, status, regime | DIRECTION, TRANSIT |
| customs-file-lines | customs_file_id, material_id | idem |

Une chaîne vide vaut `null`. Codes : 409 doublon / référence utilisée, 400 contrainte ou format, 403 rôle.

## Articles
| GET | /articles/:id/matrix | connecté | coloris × tailles + variantes |
| POST | /articles/:id/variants/generate | DIRECTION, CHEF_PRODUCTION | crée les SKU manquants `CODE-COULEUR-TAILLE` (idempotent) |

## Magasin (Phase 2)
| Méthode | Chemin | Rôle | Description |
|---|---|---|---|
| CRUD | /receipts, /receipt-lines, /fabric-rolls, /inventories, /inventory-lines, /waste-declarations | voir README | brouillons ; verrouillés par la base après validation |
| POST | /receipts/:id/validate | DIRECTION, MAGASINIER | entrée en stock → `{movements, warnings[]}` |
| POST | /receipts/:id/cancel | idem | brouillon → ANNULE |
| POST | /stock/vouchers | DIRECTION, MAGASINIER, CHEF_PRODUCTION | `{kind, from_warehouse_id, to_warehouse_id, notes, lines:[{roll_id} \| {material_id, quantity, customs_file_id?, color_id?}]}` ; kind = SORTIE_COUPE, SORTIE_ATELIER, RETOUR, TRANSFERT, CHUTE, CONSOMMATION → `{voucher_number, movements}` |
| POST | /inventories/:id/snapshot | DIRECTION, MAGASINIER | crée les lignes théoriques |
| POST | /inventories/:id/validate | idem | toutes lignes comptées → ajustements `{adjustments[]}` |
| GET | /stock | connecté | `?warehouse_id&material_id&color_id&category&q` |
| GET | /stock/lots | connecté | idem + `customs_file_id` (stock par dossier DUM) |
| GET | /stock-movements | connecté | consultation seule, filtres kind, material_id, roll_id, customs_file_id, voucher_number… |
| GET | /fabric-rolls/:id/history | connecté | mouvements du rouleau |
| GET | /customs/clearance | connecté | `?customs_file_id&open=true` : importé, reçu, consommé, en stock, chutes, reliquat |
