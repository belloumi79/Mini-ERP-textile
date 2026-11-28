# Installe textile-erp-api comme service Windows avec NSSM (https://nssm.cc, gratuit).
# Exécuter en administrateur depuis le dossier qui contient textile-erp-api.exe, .env et nssm.exe.
$ErrorActionPreference = "Stop"
$dir = Split-Path -Parent $MyInvocation.MyCommand.Path
$exe = Join-Path $dir "textile-erp-api.exe"
$nssm = Join-Path $dir "nssm.exe"
if (-not (Test-Path $exe))  { throw "textile-erp-api.exe introuvable dans $dir" }
if (-not (Test-Path $nssm)) { throw "nssm.exe introuvable : téléchargez-le sur https://nssm.cc/download" }
New-Item -ItemType Directory -Force -Path (Join-Path $dir "logs") | Out-Null

& $nssm install TextileErpApi $exe
& $nssm set TextileErpApi AppDirectory $dir
& $nssm set TextileErpApi DisplayName "Mini-ERP Textile - API"
& $nssm set TextileErpApi Start SERVICE_AUTO_START
& $nssm set TextileErpApi DependOnService postgresql-x64-16
& $nssm set TextileErpApi AppStdout (Join-Path $dir "logs\api.log")
& $nssm set TextileErpApi AppStderr (Join-Path $dir "logs\api.log")
& $nssm set TextileErpApi AppRotateFiles 1
& $nssm set TextileErpApi AppRotateBytes 10485760

# Ouvre le port 8080 sur le réseau local uniquement
New-NetFirewallRule -DisplayName "Textile ERP API 8080" -Direction Inbound -Protocol TCP -LocalPort 8080 -Profile Domain,Private -Action Allow | Out-Null

& $nssm start TextileErpApi
Write-Host "Service installé. Test : http://localhost:8080/api/v1/health"
