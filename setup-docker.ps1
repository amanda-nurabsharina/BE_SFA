<#
.SYNOPSIS
  Helper setup Docker Desktop untuk Windows (untuk menjalankan full stack Santani SFA + build APK Android lokal).
  Jalankan PowerShell sebagai Administrator: .\setup-docker.ps1
#>

Write-Host "=== Santani SFA — Setup Docker Desktop ===" -ForegroundColor Cyan

# 1. Cek apakah Docker sudah terpasang
$docker = Get-Command docker -ErrorAction SilentlyContinue
if ($docker) {
    Write-Host "[OK] Docker sudah terpasang di: $($docker.Source)" -ForegroundColor Green
    docker --version
    docker compose version
    exit 0
}

# 2. Cek WSL2
Write-Host "[1/2] Memeriksa WSL2..." -ForegroundColor Yellow
$wsl = Get-Command wsl -ErrorAction SilentlyContinue
if (-not $wsl) {
    Write-Host "Mengaktifkan WSL2 (diperlukan Docker Desktop)..." -ForegroundColor Yellow
    wsl --install --no-distribution
}

# 3. Install Docker Desktop via winget
Write-Host "[2/2] Menginstall Docker Desktop via winget..." -ForegroundColor Yellow
winget install -e --id Docker.DockerDesktop --accept-package-agreements --accept-source-agreements

Write-Host ""
Write-Host "Instalasi selesai! Langkah selanjutnya:" -ForegroundColor Green
Write-Host "  1. Restart komputer jika diminta oleh WSL2 / Docker Desktop."
Write-Host "  2. Buka aplikasi Docker Desktop sampai status 'Engine running'."
Write-Host "  3. Jalankan full stack:  cd C:\Jody\Santani\Sales\BE_SS ; docker compose up -d --build"
Write-Host "  4. Build APK Android:    cd C:\Jody\Santani\Sales\MOBILE_SS ; .\build-apk.ps1"
