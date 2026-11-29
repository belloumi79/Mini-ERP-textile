# Guide administrateur

## Installation
1. PostgreSQL 16 : exécuter `create-database.sql` (utilisateur `erp_app`, jamais `postgres` pour l'application).
2. Copier `.env.example` en `.env` : `DATABASE_URL`, `JWT_SECRET` (au moins 32 caractères aléatoires), `ADMIN_PASSWORD` pour le premier démarrage.
3. Windows : `install-service.ps1` (NSSM). Ubuntu / Debian : `sudo ./install-service.sh` (systemd).
4. Postes : client Windows (zip) ; tablettes : APK. Au premier lancement, saisir `http://<serveur>:8080`.

## Sauvegardes (obligatoire)
- Tous les jours à 22:00 : `backup.ps1` (Planificateur de tâches) ou `backup.sh` (cron). Disque dédié ou NAS, 30 jours conservés.
- Copie externe chiffrée : variable `ERP_BACKUP_KEY` (7-Zip AES-256 sous Windows, GPG sous Linux). **Notez la clé hors du serveur.**
- Tous les mois : `restore-test`. Le résultat doit afficher « Restauration OK ».

## Mise à jour
`update.ps1 -NewExe …` ou `sudo ./update.sh nouveau-binaire`. Le script fait une sauvegarde *avant*, remplace le programme, vérifie la santé et revient en arrière seul en cas d'échec. Les migrations de base s'appliquent au démarrage.

## Recette et performance
- `textile-erp-tools seed` : base de démonstration pour la formation (**jamais sur la base de production**).
- `textile-erp-tools bench -clients 20 -duration 60s` depuis un poste de l'atelier : vérifie l'exigence < 500 ms.

## Comptes
Un compte nominatif par personne, jamais de compte partagé. Désactivez un compte au départ d'un salarié (ne le supprimez pas : l'audit garde son nom).
