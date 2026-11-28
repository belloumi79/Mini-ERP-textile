# Test périodique de restauration (mensuel) : restaure la dernière sauvegarde
# dans une base temporaire, compte les articles, puis supprime la base.
param(
  [string]$PgBin    = "C:\Program Files\PostgreSQL\16\bin",
  [string]$LocalDir = "D:\Sauvegardes\textile_erp"
)
$ErrorActionPreference = "Stop"
$last = Get-ChildItem $LocalDir -Filter "*.dump" | Sort-Object LastWriteTime -Descending | Select-Object -First 1
if (-not $last) { throw "aucune sauvegarde trouvée" }
& "$PgBin\dropdb.exe" -h localhost -U postgres --if-exists textile_restore_test
& "$PgBin\createdb.exe" -h localhost -U postgres textile_restore_test
& "$PgBin\pg_restore.exe" -h localhost -U postgres -d textile_restore_test --no-owner $last.FullName
$n = & "$PgBin\psql.exe" -h localhost -U postgres -d textile_restore_test -tAc "SELECT count(*) FROM articles"
& "$PgBin\dropdb.exe" -h localhost -U postgres textile_restore_test
Write-Host "Restauration OK depuis $($last.Name) : $n articles"
