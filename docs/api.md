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

## Production & expédition (Phase 3)
| Méthode | Chemin | Rôle | Description |
|---|---|---|---|
| CRUD | /customer-orders, /customer-order-lines | DIRECTION | lignes verrouillées hors brouillon |
| POST | /customer-orders/:id/confirm, /draft, /cancel, /close | DIRECTION | transitions de statut |
| GET/PUT | /customer-orders/:id/matrix | lecture : connecté ; écriture : DIRECTION | grille `{article_id, cells:[{color_id, size_item_id, quantity, unit_price?}]}` ; 0 supprime la ligne |
| GET | /customer-orders/:id/requirements | connecté | besoin matière (BOM + pertes) vs stock |
| GET | /customer-orders/:id/progress | connecté | commandé, coupé, OK, rebuts, expédié par SKU |
| CRUD | /cutting-orders, /cutting-order-sizes | DIRECTION, CHEF_PRODUCTION | verrouillés après lancement (notes exceptées) |
| POST | /cutting-orders/:id/fill-from-order | idem | reste à couper par taille |
| POST | /cutting-orders/:id/start | idem | `{coupe_warehouse_id, roll_ids[]}` → `{issued_m, theoretical_m, warnings}` |
| POST | /cutting-orders/:id/rolls | idem | rouleaux supplémentaires (en coupe) |
| POST | /cutting-orders/:id/complete | idem | `{rolls:[{roll_id, returned_m, end_bit_m}], sizes:[{size_item_id, cut_qty}], return_warehouse_id, chutes_warehouse_id, bundle_size}` → `{bundles, yield}` |
| POST | /cutting-orders/:id/close, /cancel | idem | |
| GET | /cutting-orders/:id/yield, /bundles | connecté | rendement ; paquets avec avancement |
| GET | /cutting-order-rolls, /cut-bundles, /production-events, /export-imputations | connecté | consultation |
| POST | /production/events | DIRECTION, CHEF_PRODUCTION | `{bundle_code \| bundle_id, stage, quantity?, workstation_id?, notes?}` ; sans quantité = tout le disponible |
| DELETE | /production/events/:id | idem | refusé si le flux du paquet devient incohérent |
| GET | /production/wip | connecté | `?cutting_order_id&order_id&q&open=true` |
| GET | /production/daily | connecté | `?date=AAAA-MM-JJ` par poste et étape |
| CRUD | /shipments, /shipment-cartons, /shipment-lines | DIRECTION, TRANSIT, MAGASINIER | colisage verrouillé dès « prête » |
| POST | /shipments/:id/pack | idem | `{order_line_id, quantity, per_carton, gross_kg?, net_kg?, dimensions_cm?}` |
| POST | /shipments/:id/ready, /unready | idem | contrôle des produits finis disponibles |
| POST | /shipments/:id/ship | DIRECTION, TRANSIT | exige `export_declaration` → `{imputations, warnings}` |
| GET | /shipments/:id/packing-list | connecté | JSON ou `?format=csv` |

## Phase 4 — outils de recette (`textile-erp-tools`)

Pas de nouvel endpoint. L'outil passe par l'API existante avec un compte ADMIN :

- `seed` : crée référentiels, dossier AT-DEMO-1, rouleaux, commandes DEMO-*, ordres de coupe, paquets, saisies atelier et 2 expéditions. Refuse de tourner si des commandes DEMO-* existent déjà.
- `bench` : N clients simultanés appellent `/stock`, `/stock/lots`, `/fabric-rolls?q=`, `/customs/clearance`, `/production/wip`, `/production/daily`, `/customer-orders/:id/matrix`, `/customer-orders/:id/requirements`, `/cutting-orders/:id/yield`, `/audit` ; affiche médiane / p95 / max et sort en code 3 si un p95 dépasse 500 ms.
