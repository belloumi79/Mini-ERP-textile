# Guide transit / douane

**Votre rôle** : dossiers d'admission temporaire, expéditions, apurement.

## Dossier AT
*Dossiers douane* → **+** : n° dossier, n° DUM, régime, date de déclaration, bureau, délai d'apurement. Saisissez une ligne par matière importée.
La **date de déclaration** fixe l'ordre de consommation (le plus ancien d'abord) : ne la laissez pas vide.

## Expédition
1. *Expéditions* → **+** : client, mode de transport.
2. ⋮ → **Colisage : ajouter des cartons** : commande, ligne (SKU), quantité, pièces par carton, poids par carton. Les cartons sont numérotés automatiquement.
3. ⋮ → **Valider le colisage** : l'application vérifie qu'il y a assez de pièces contrôlées OK.
4. Saisissez le **n° de déclaration d'exportation**, la facture et le conteneur.
5. ⋮ → **Expédier** : la matière incorporée (nomenclature × pièces) est imputée sur les dossiers AT. Lisez les alertes « non couvert ».
6. **Liste de colisage** : à l'écran, ou en CSV pour Excel (`/shipments/<id>/packing-list?format=csv`).

## Apurement
*Apurement* : importé, reçu, consommé, en stock, exporté, chutes déclarées, **reliquat** et **écart de consommation**.
Un écart positif est une perte à justifier : déclarez les chutes et déchets dans *Déclarations de chutes*.
