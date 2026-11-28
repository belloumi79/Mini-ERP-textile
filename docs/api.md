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
