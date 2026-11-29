# Cahier de recette — Mini-ERP Textile Loi 72

Chaque cas se joue sur la base de démonstration (`textile-erp-tools seed`), puis sur les données réelles d'un dossier pilote.
Cocher **OK / KO**, noter l'écart et la personne qui a testé. Un KO bloquant empêche la mise en production.

Légende rôles : ADM administrateur · DIR direction · MAG magasinier · CHP chef de production · TRS transit.

## 0. Préparation
| # | Action | Résultat attendu | OK/KO |
|---|---|---|---|
| 0.1 | Installer PostgreSQL 16, créer la base (`create-database.sql`), installer le service (`install-service.ps1` ou `install-service.sh`) | `http://serveur:8080/api/v1/health` répond `ok` depuis un poste du LAN | |
| 0.2 | `textile-erp-tools seed -url http://serveur:8080 -password …` | « Terminé », 20 articles, environ 340 rouleaux, environ 150 paquets, 2 expéditions | |
| 0.3 | `textile-erp-tools bench -url http://serveur:8080 -clients 20 -duration 60s` depuis un poste de l'atelier | « Exigence < 500 ms (p95) : CONFORME » | |

## 1. Sécurité et comptes
| # | Action | Résultat attendu | OK/KO |
|---|---|---|---|
| 1.1 | 5 mots de passe faux de suite | compte bloqué temporairement, message en français | |
| 1.2 | MAG ouvre Administration > Utilisateurs | menu absent / accès refusé | |
| 1.3 | ADM crée un utilisateur, le désactive | la personne ne peut plus se connecter | |
| 1.4 | Modifier un article puis ouvrir le journal d'audit | qui, quand, valeurs avant / après | |

## 2. Référentiels
| # | Action | Résultat attendu | OK/KO |
|---|---|---|---|
| 2.1 | Créer un article, 2 coloris, générer les SKU | grille coloris × tailles complète, SKU `ARTICLE-COULEUR-TAILLE` | |
| 2.2 | Saisir la nomenclature (tissu, boutons, étiquettes) | lignes visibles, taux de perte accepté | |
| 2.3 | Code déjà utilisé | refus avec message clair | |

## 3. Magasin et douane
| # | Action | Résultat attendu | OK/KO |
|---|---|---|---|
| 3.1 | TRS crée un dossier AT avec ses lignes (DUM) | dossier OUVERT | |
| 3.2 | MAG crée un bon d'entrée lié au dossier, saisit les rouleaux (métrage déclaré / mesuré), valide | rouleaux EN_STOCK, alerte si écart > 1 % par rouleau ou > 2 % par ligne | |
| 3.3 | Modifier un bon validé | refus | |
| 3.4 | Sortie accessoires (BSA) supérieure au stock | refus « stock insuffisant » | |
| 3.5 | Sortie accessoires sur deux dossiers | consommation du dossier le plus ancien d'abord (FIFO) | |
| 3.6 | Inventaire du magasin, saisir un écart, valider | mouvements d'ajustement, stock corrigé | |
| 3.7 | Historique d'un rouleau | toutes les étapes depuis la réception | |

## 4. Commandes et coupe
| # | Action | Résultat attendu | OK/KO |
|---|---|---|---|
| 4.1 | DIR saisit une commande en grille, ouvre « Besoins matière » | besoin = quantités × consommation × (1 + perte), manque éventuel | |
| 4.2 | Confirmer, puis modifier la grille | refus tant que la commande n'est pas repassée en brouillon | |
| 4.3 | CHP crée l'ordre de coupe, « Reprendre les quantités de la commande », saisit placement et plis | ratios par taille proposés | |
| 4.4 | Lancer la coupe avec 2 rouleaux de bains différents | alerte « bains différents » | |
| 4.5 | Lancer avec un rouleau d'un autre tissu ou coloris | refus | |
| 4.6 | Terminer la coupe (métrage rendu, bout de rouleau) | rouleau rendu EN_STOCK, chute au dépôt CHUTES, paquets créés, rendement affiché | |
| 4.7 | Modifier les plis d'un ordre lancé | refus (seules les notes changent) | |

## 5. Atelier
| # | Action | Résultat attendu | OK/KO |
|---|---|---|---|
| 5.1 | Tablette : étape « Entrée chaîne », scanner un paquet | toutes les pièces du paquet enregistrées | |
| 5.2 | « Sortie chaîne » d'un paquet jamais entré | refus | |
| 5.3 | Contrôle : 2 rebuts avec défaut, puis le reste OK | en-cours à zéro pour ce paquet | |
| 5.4 | Couper le Wi-Fi, saisir, rétablir | bandeau « hors ligne », saisie rejouée au retour | |
| 5.5 | « Production du jour » | quantités par poste et par étape | |

## 6. Expédition et apurement
| # | Action | Résultat attendu | OK/KO |
|---|---|---|---|
| 6.1 | Colisage d'une quantité > pièces contrôlées OK, puis « Valider » | refus avec le détail par SKU | |
| 6.2 | Colisage correct (cartons, poids), valider | statut PRETE, colisage verrouillé | |
| 6.3 | Expédier sans déclaration d'export | refus | |
| 6.4 | Saisir la déclaration, expédier | imputations par matière sur le dossier AT, dossier PARTIEL | |
| 6.5 | Liste de colisage CSV ouverte dans Excel | colonnes et accents corrects, une ligne par carton / SKU | |
| 6.6 | Tableau d'apurement | importé, consommé, exporté, chutes, reliquat, écart cohérents avec les cas ci-dessus | |

## 7. Exploitation
| # | Action | Résultat attendu | OK/KO |
|---|---|---|---|
| 7.1 | Sauvegarde planifiée (22:00) | fichier `.dump` du jour sur le disque dédié / NAS, copie chiffrée externe | |
| 7.2 | `restore-test` | « Restauration OK », comptes identiques à la base de production | |
| 7.3 | Mise à jour avec `update.ps1` / `update.sh` | sauvegarde « avant-maj » créée, service redémarré, santé OK | |
| 7.4 | Redémarrer le serveur | service API relancé seul | |

**Décision de mise en production** : date ………… · signatures Direction / Responsable informatique.
