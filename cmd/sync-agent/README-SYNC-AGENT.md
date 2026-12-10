# Santani Accurate 5 Enterprise Sync Agent

Program ringan (1 file `.exe`) untuk dipasang di **PC Server Accurate 5 Enterprise (v5.0.20)** di kantor agar:
1. **Tarik Data 100% Otomatis (Read-Only)**: Membaca Master Produk, Harga, HPP, Stok, Kios (Customer), dan Vendor langsung dari Firebird `.gdb` setiap 15 menit tanpa risiko merusak jurnal Accurate.
2. **Auto-Download PO XML**: Mengunduh semua PO yang sudah disetujui ke `C:\SantaniSync\PO_Siap_Import.xml` agar Admin cukup **1-klik `Berkas → Ekspor Impor Transaksi → Impor Transaksi (XML)`** di Accurate 5.

## Cara Install di PC Server Accurate (3 Langkah)
1. Salin `santani-accurate-agent.exe` dan `agent.env.example` ke folder `C:\SantaniSync\`.
2. Ubah nama `agent.env.example` menjadi `agent.env`, lalu isi:
   - `SANTANI_API_URL` (URL server Santani SFA Anda)
   - `ACCURATE_DB_ALIAS` (`PRATAMA` / `PRATAMA 2` / `GABUNGAN`)
   - `FIREBIRD_DSN` (contoh: `SYSDBA:masterkey@127.0.0.1:3050/D:/Accurate/PRATAMA.GDB`)
3. Uji 1 kali:
   ```powershell
   .\santani-accurate-agent.exe --once
   ```
   Jika berhasil, jalankan terus di background (`.\santani-accurate-agent.exe`) atau daftarkan di **Windows Task Scheduler** saat startup.
