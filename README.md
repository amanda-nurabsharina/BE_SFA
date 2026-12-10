# Santani SFA — Backend API (`BE_SS`)

Backend REST API berbasis **Grit Framework Architecture** (Go + Gin + GORM + PostgreSQL/SQLite + Redis + MinIO + Docker) dengan **Pluggable Accurate Connector** (`Mock`, `Accurate Online`, `Accurate 5 Bridge`) dan **APK Release Server**.

## 1. Jalankan Lokal (Langsung Tanpa Docker)
```powershell
cd C:\Jody\Santani\Sales\BE_SS
go run ./cmd/api
# API aktif di http://localhost:8080 (otomatis pakai SQLite dev + data demo PT Santani Agro Perkasa)
```

## 2. Jalankan Full Stack dengan Docker (PostgreSQL + Redis + MinIO + API + Web)
Jika Docker Desktop belum terpasang, jalankan PowerShell sebagai **Administrator**:
```powershell
.\setup-docker.ps1
```
Setelah Docker Desktop berjalan:
```powershell
docker compose up -d --build
```
- Web Dashboard: `http://localhost:3000`
- Public APK Download Page: `http://localhost:3000/download-apk`
- Backend API: `http://localhost:8080/health`

## 3. Akun Demo Default (Password: `santani123`)
- **Direktur**: `direktur@santani.co.id`
- **Manager**: `manager@santani.co.id`
- **Sales**: `budi.sales@santani.co.id`, `agus.sales@santani.co.id`, `dewi.sales@santani.co.id`
- **Admin**: `admin@santani.co.id`
