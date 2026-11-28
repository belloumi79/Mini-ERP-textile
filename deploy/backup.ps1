# Sauvegarde quotidienne PostgreSQL (format custom pg_dump) + rotation + copie externe chiffrée.
# Planifier via le Planificateur de tâches Windows (ex. tous les jours à 22:00).
# Le mot de passe est lu depuis %APPDATA%\postgresql\pgpass.conf (jamais dans ce script).
param(
  [string]$PgBin     = "C:\Program Files\PostgreSQL\16\bin",
  [string]$Database  = "textile_erp",
  [string]$User      = "erp_app",
  [string]$LocalDir  = "D:\Sauvegardes\textile_erp",        # disque dédié / NAS
  [string]$ExternalDir = "",                                 # ex. \\NAS\externe ou clé USB
  [int]$KeepDays     = 30
)
$ErrorActionPreference = "Stop"
New-Item -ItemType Directory -Force -Path $LocalDir | Out-Null
$stamp = Get-Date -Format "yyyy-MM-dd_HHmm"
$file = Join-Path $LocalDir "textile_erp_$stamp.dump"

& "$PgBin\pg_dump.exe" -h localhost -U $User -F c -Z 6 -f $file $Database
if ($LASTEXITCODE -ne 0) { throw "pg_dump a échoué ($LASTEXITCODE)" }

# Vérification minimale : l'archive est lisible
& "$PgBin\pg_restore.exe" --list $file | Out-Null
if ($LASTEXITCODE -ne 0) { throw "archive illisible : $file" }

# Copie externe chiffrée (7-Zip gratuit, AES-256). Mot de passe dans la variable d'environnement ERP_BACKUP_KEY.
if ($ExternalDir -ne "") {
  $7z = "C:\Program Files\7-Zip\7z.exe"
  if (-not $env:ERP_BACKUP_KEY) { throw "ERP_BACKUP_KEY non défini" }
  & $7z a -t7z -mhe=on "-p$($env:ERP_BACKUP_KEY)" (Join-Path $ExternalDir "textile_erp_$stamp.7z") $file | Out-Null
}

Get-ChildItem $LocalDir -Filter "*.dump" | Where-Object { $_.LastWriteTime -lt (Get-Date).AddDays(-$KeepDays) } | Remove-Item
Write-Host "Sauvegarde OK : $file"
