# Mise à jour de l'API (Windows) : sauvegarde AVANT, remplacement de l'exe, contrôle de santé,
# retour arrière automatique (exe + base) si l'API ne redémarre pas.
# Usage (administrateur) : .\update.ps1 -NewExe C:\Telechargements\textile-erp-api.exe
param(
  [Parameter(Mandatory = $true)][string]$NewExe,
  [string]$Dir       = "C:\TextileERP",
  [string]$PgBin     = "C:\Program Files\PostgreSQL\16\bin",
  [string]$Database  = "textile_erp",
  [string]$User      = "erp_app",
  [string]$BackupDir = "D:\Sauvegardes\textile_erp",
  [int]$Port         = 8080
)
$ErrorActionPreference = "Stop"
New-Item -ItemType Directory -Force -Path $BackupDir | Out-Null
$dump = Join-Path $BackupDir ("avant-maj_" + (Get-Date -Format "yyyy-MM-dd_HHmmss") + ".dump")
Write-Host "1/4 Sauvegarde avant mise à jour : $dump"
& "$PgBin\pg_dump.exe" -h localhost -U $User -F c -Z 6 -f $dump $Database
if ($LASTEXITCODE -ne 0) { throw "pg_dump a échoué : mise à jour annulée" }
& "$PgBin\pg_restore.exe" --list $dump | Out-Null
if ($LASTEXITCODE -ne 0) { throw "sauvegarde illisible : mise à jour annulée" }

Write-Host "2/4 Remplacement de l'exe"
Stop-Service TextileErpApi
$exe = Join-Path $Dir "textile-erp-api.exe"
Copy-Item $exe "$exe.prev" -Force
Copy-Item $NewExe $exe -Force

Write-Host "3/4 Redémarrage (les migrations s'appliquent au démarrage)"
Start-Service TextileErpApi
for ($i = 0; $i -lt 30; $i++) {
  try {
    Invoke-RestMethod "http://localhost:$Port/api/v1/health" -TimeoutSec 3 | Out-Null
    Write-Host "4/4 OK : mise à jour réussie"; exit 0
  } catch { Start-Sleep -Seconds 2 }
}
Write-Warning "ÉCHEC : retour arrière (exe précédent + restauration de la base)"
Stop-Service TextileErpApi
Copy-Item "$exe.prev" $exe -Force
& "$PgBin\pg_restore.exe" -h localhost -U $User -d $Database --clean --if-exists --no-owner $dump
Start-Service TextileErpApi
exit 1
