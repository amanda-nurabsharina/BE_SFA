# Dokumentasi Lengkap Integrasi & Sinkronisasi Accurate 5 Enterprise — Santani SFA

Dokumen ini menjadi panduan resmi operasional dan teknis untuk menghubungkan **Santani SFA** (`BE_SS`, `FE_SS`, `MOBILE_SS`) dengan **CPSSoft Accurate 5 Enterprise Edition (`v5.0.20 Build 1868`, database Firebird `.gdb`)** menggunakan dua metode yang saling melengkapi:
1. **Metode Manual (CSV/Excel & XML)** — langsung bisa dipakai hari ini tanpa instalasi di PC Server Accurate.
2. **Metode Otomatis (`santani-accurate-agent.exe`)** — sinkronisasi terjadwal setiap 15 menit secara **Read-Only** langsung dari database Firebird Accurate 5.

---

## 1. Arsitektur Integrasi & Prinsip Keamanan

```text
[PC Server / Admin Kantor (LAN)]                          [Server Santani SFA (Docker / Cloud)]
┌───────────────────────────────────────────────┐         ┌─────────────────────────────────────┐
│ Accurate 5 Enterprise (v5.0.20 · Firebird)    │         │  BE_SS — Go REST API                │
│ Alias: PRATAMA / PRATAMA 2 / GABUNGAN         │         │  POST /api/v1/accurate/agent-push   │
│ Port 3050 (LAN ONLY - tidak dibuka ke publik) │         │  GET  /api/v1/accurate/agent-export │
│   ├──(1) SELECT Read-Only──▶ Sync Agent ──────┼─HTTPS──▶│  POST /api/v1/accurate/import-csv   │
│   │                          (tiap 15 mnt)    │(API Key)│  GET  /api/v1/accurate/export-xml   │
│   │  ◀──(2) 1-Klik Import─── PO_Siap_Import   │◀────────┤              │                      │
│   │                         .xml (otomatis)   │         │      PostgreSQL / SQLite            │
│   └──(Alt) Export Excel ──▶ CSV ──────────────┼─Upload─▶│      FE_SS (Web) & MOBILE_SS (APK)  │
└───────────────────────────────────────────────┘         └─────────────────────────────────────┘
```

**Prinsip Keamanan Data Accurate (Wajib Diperhatikan):**
1. **100% Read-Only ke Firebird**: Sync Agent hanya menjalankan query `SELECT`. **Tidak pernah** melakukan `INSERT`, `UPDATE`, atau `DELETE` langsung ke tabel Firebird Accurate 5 agar nomor faktur, kartu stok, dan jurnal akuntansi Accurate tetap 100% utuh.
2. **Port `3050` Tidak Dibuka ke Internet**: Database Firebird tetap tertutup aman di dalam jaringan LAN kantor. Komunikasi keluar hanya dilakukan oleh `santani-accurate-agent.exe` via HTTPS dengan kunci rahasia `X-Agent-Key`.
3. **PO Masuk via Format Resmi `NMEXML`**: Semua PO dari Sales yang sudah di-approve diekspor ke format XML resmi Accurate 5 sehingga validasi stok, pajak, dan jurnal tetap diproses oleh mesin Accurate 5 sendiri.

---

## 2. Perbandingan Metode Manual vs Otomatis

| Aspek | Metode 1: Manual (CSV & XML) | Metode 2: Otomatis (`santani-accurate-agent.exe`) |
| :--- | :--- | :--- |
| **Kesiapan** | **Langsung siap dipakai sekarang** | Perlu 1x pasang file `.exe` di PC Server/Admin LAN |
| **Tarik Master Data & Stok** | Admin export Excel → Save CSV → Upload di Web | **100% Otomatis tiap 15 menit** (Firebird Read-Only) |
| **Kirim PO ke Accurate 5** | Klik `Export XML PO` di Web → Import XML di Accurate | File `PO_Siap_Import.xml` **otomatis terunduh** → Admin 1-klik Import XML |
| **Entitas Didukung** | Produk/Stok/HPP, Kios, Vendor, Piutang (AR), Hutang (AP) | Produk/Stok/HPP, Kios, Vendor (+ auto-download XML PO) |
| **Rekomendasi Pemakaian** | Fase awal / migrasi data awal / backup saat agent mati | **Operasional harian jangka panjang** |

---

## 3. Panduan Lengkap Metode 1 — Import & Export Manual

### A. Tarik Data dari Accurate 5 → Santani SFA (Import CSV)

1. Login ke **Santani SFA Web** sebagai **Direktur** atau **Admin** → buka menu **Log & Accurate** → pilih tab **`Import Data Manual (CSV / Excel)`**.
2. Pilih jenis data yang akan di-import, lalu klik **`Download Template CSV`** (endpoint `/api/v1/accurate/csv-template/<entity>`).
3. Di **Accurate 5 Enterprise**, export daftar terkait ke Excel, sesuaikan urutan kolom mengikuti template, lalu di Excel klik **`File → Save As → CSV (Comma delimited) (*.csv)`**. *(Pemisah `,` dan `;` Excel Indonesia otomatis terdeteksi.)*
4. Unggah file `.csv` di Web Admin → klik **`Import CSV Sekarang`**. Data dengan kode/SKU yang sama otomatis diperbarui (upsert).

#### Spesifikasi Kolom CSV (5 Entitas)

| Entity (`entity`) | Urutan Kolom Header CSV | Keterangan |
| :--- | :--- | :--- |
| **`products`** | `sku,name,category,unit,sell_price,hpp,stock,min_stock` | Kunci unik: `sku`. |
| **`kiosks`** | `code,name,owner_name,phone,address,city,area,credit_limit,ar_balance` | Kunci unik: `code`. |
| **`vendors`** | `code,name,vendor_type,category,contact_name,phone,city,default_term_days,bank_account` | `vendor_type`: `supplier` / `ekspedisi`. |
| **`invoices_ar`** | `invoice_no,kiosk_code,invoice_date,due_date,amount,paid_amount` | Tanggal: `YYYY-MM-DD` / `DD/MM/YYYY`. |
| **`payables_ap`** | `bill_no,vendor_code,vendor_type,due_date,amount,paid_amount,reference_text` | Tagihan `> Rp 10 Jt` otomatis perlu Approval. |

### B. Kirim PO dari Santani SFA → Accurate 5 (Export & Import XML)

1. Buka menu **Log & Accurate** di Web Admin → klik **`Export XML PO (Accurate 5)`** untuk mengunduh `santani-sales-orders-accurate5.xml`.
2. Di **Accurate 5 Enterprise**: klik **`Berkas` → `Ekspor Impor Transaksi` → `Impor Transaksi`** → pilih file XML → klik **`Impor Data`**.

---

## 4. Panduan Lengkap Metode 2 — Sync Otomatis (`santani-accurate-agent.exe`)

### Langkah 1 — Salin File ke PC Server Accurate
Buat folder `C:\SantaniSync\` dan salin:
- `santani-accurate-agent.exe`
- `cmd/sync-agent/agent.env.example` → ubah nama menjadi **`agent.env`**

### Langkah 2 — Isi `C:\SantaniSync\agent.env`
```ini
SANTANI_API_URL=https://api.santani.co.id
ACCURATE_AGENT_KEY=santani-acc5-agent-key-2026
ACCURATE_DB_ALIAS=PRATAMA
FIREBIRD_DSN=SYSDBA:masterkey@127.0.0.1:3050/D:/Accurate/PRATAMA.GDB
XML_OUTPUT_DIR=C:\SantaniSync
SYNC_INTERVAL_MINUTES=15
```

### Langkah 3 — Uji Coba 1 Kali
```powershell
cd C:\SantaniSync
.\santani-accurate-agent.exe --once
```

### Langkah 4 — Jalankan Otomatis via Windows Task Scheduler
1. Buka **Task Scheduler** → **`Create Task...`**
2. **General**: Name `Santani Accurate 5 Sync Agent`, pilih `Run whether user is logged on or not`.
3. **Triggers**: `New...` → `At startup`.
4. **Actions**: `New...` → Program: `C:\SantaniSync\santani-accurate-agent.exe`, Start in: `C:\SantaniSync`.
5. **Settings**: Hapus centang batas durasi jalan, centang auto-restart jika gagal setiap 5 menit → **OK** → klik kanan → **Run**.

### Tabel Accurate 5 yang Dibaca (Read-Only)
- `ITEM`: `ITEMNO`, `ITEMDESCRIPTION`, `UNIT1`, `UNITPRICE`, `COST`, `QUANTITY`, `MINIMUMQTY`
- `PERSONDATA` (`PERSONTYPE = 0`): Customer/Kios (`PERSONNO`, `NAME`, `PHONE`, `ADDRESSLINE1`, `CITY`, `CREDITLIMIT`, `BALANCE`)
- `PERSONDATA` (`PERSONTYPE = 1`): Vendor/Supplier (`PERSONNO`, `NAME`, `PHONE`, `CITY`, `BALANCE`)

---

## 5. Troubleshooting Cepat

| Masalah | Penyebab | Solusi |
| :--- | :--- | :--- |
| `ping firebird gagal` | Service Firebird mati / port `3050` terblokir | Pastikan service `Firebird Server` aktif di `services.msc`; uji dengan `127.0.0.1:3050` di PC server. |
| `invalid user name or password` | Menggunakan akun aplikasi Accurate (`MARTIN`) | Gunakan user database Firebird (`SYSDBA` atau user Read-Only Firebird). |
| `X-Agent-Key tidak valid` | Kunci di `agent.env` beda dengan `BE_SS/.env` | Samakan nilai `ACCURATE_AGENT_KEY` di kedua sisi. |
| Import CSV 0 baris | File masih `.xlsx` bukan `.csv` | Lakukan `Save As → CSV (Comma delimited)` di Excel sesuai urutan header template. |
