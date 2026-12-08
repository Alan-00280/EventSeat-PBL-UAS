# Postman — EventSeat Contributor 1 (Raka)

Satu file, sekali import, langsung siap dipakai:

- **Collection:** `postman/EventSeat-Contributor1.postman_collection.json`
- **Seed admin (sekali saja):** `postman/bootstrap-admin.sql`

Koleksi ini menyimpan semua variabel di level **collection**. Artinya kamu **tidak perlu** membuat/import Postman Environment terpisah. Cukup import collection, lalu jalankan.

---

## 1. Prasyarat

1. **PostgreSQL, MongoDB, dan Redis** berjalan.
2. Database `eventseat_db` sudah ada dan migrasi `001`–`007` sudah diterapkan.
3. Akun `admin_uji` sudah ada (lihat langkah 2).
4. File `.env` memakai:
   - `DB_NAME=eventseat_db`
   - `APP_PORT=3000`
5. Server berjalan dari root proyek:

   ```powershell
   go run . -role=all
   ```

   Jika tidak sedang menguji background job/Redis, `go run . -role=api` juga cukup untuk seluruh request Postman. Untuk T-20, gunakan `-role=all` atau pastikan Redis aktif.

---

## 2. Seed akun admin (sekali saja)

Jalankan dari root proyek:

```powershell
$env:PGPASSWORD="isi_password_postgres_kamu"
psql -U postgres -d eventseat_db -f postman/bootstrap-admin.sql
```

Isi file tersebut membuat `admin_uji` dengan password yang sama seperti `staff_event`, yaitu:

```text
Password123!
```

Alternatif langsung via `psql`:

```powershell
psql -U postgres -d eventseat_db -c 'INSERT INTO users (username, email, password, role, is_active) VALUES ($$admin_uji$$, $$admin@eventseat.com$$, (SELECT password FROM users WHERE username = $$staff_event$$), $$admin$$, TRUE) ON CONFLICT ((LOWER(username))) DO UPDATE SET role = $$admin$$;'
```

---

## 3. Import & jalankan

1. Buka Postman → **Import** → pilih `EventSeat-Contributor1.postman_collection.json`.
2. Pastikan collection variable `baseUrl` = `http://localhost:3000/api/v1`.
3. Buka **Collection Runner** → pilih koleksi ini → **Run**.
4. Jalankan folder secara berurutan (collection runner sudah menjaga urutan):
   `00` → `01` → `02` → … → `09`.

Semua token dan ID akan terisi otomatis. Tidak ada request yang perlu kamu copy-paste manual.

> **Catatan rate limit:** endpoint login dibatasi 5 percobaan/menit. Jika menjalankan ulang seluruh koleksi, tunggu ±60 detik agar tidak kena `429`.

> **Catatan jadwal:** folder `01` membuat slot waktu sesi secara otomatis dan acak di masa depan. Tujuannya agar koleksi aman dijalankan berulang kali tanpa bentrok dengan registrasi lama milik akun uji. Kamu tidak perlu mengubah tanggal manual.

---

## 4. Isi koleksi

| Folder | Isi | Expected |
|---|---|---|
| `00 · Persiapan, Login & Profil` | Cek server, login 4 akun, ambil ID dari `/auth/me` | 200 |
| `01 · Bootstrap Paket D` | Buat event draft/open/load test + 4 sesi | 201 |
| `02 · T-08 RBAC & Ownership` | Admin 200, staff/user 403, pemilik 200, bukan pemilik 403 | sesuai matriks |
| `03 · T-09 PATCH, Role & Delete` | `EMPTY_PATCH` 400, validasi 422, PATCH email 200, self-role 422, self-delete 403, dummy register→role→delete | sesuai |
| `04 · T-15 Registrasi & Riwayat` | Daftar sesi 201, kuota 5→4, duplikat 409, riwayat/ownership, event draft 409 | sesuai |
| `05 · T-16 Soft Cancel & Daftar Ulang` | Cancel 204, kuota pulih 5, daftar ulang 201 | sesuai |
| `06 · T-17 Pindah Sesi` | Non-pemilik 403, pemilik 200, kuota Sesi 1=5 & Sesi 2=4 | sesuai |
| `07 · T-18 Check-in` | User 403, staff 200 `checked_in`, scan ganda 409 | sesuai |
| `08 · T-19 Ekspor Peserta` | JSON 200, CSV 200 + `Content-Disposition`, XML 406 | sesuai |
| `09 · T-20 Load Test` | Cek sesi 20 kursi + perintah terminal + cek kapasitas akhir | manual |

### Variabel yang diisi otomatis

`TOKEN_ADMIN`, `TOKEN_STAFF`, `TOKEN_USER`, `TOKEN_SITI`, `id_admin`, `id_staff`, `id_budi`, `id_siti`, `id_dummy`, `draft_ev_id`, `draft_sess_id`, `open_ev_id`, `sess1_id`, `sess2_id`, `lt_ev_id`, `sess20_id`, `reg_id`, `reg_id_budi`, `ticket_code_budi`.

---

## 5. T-20 — Load test 100 vs 20

T-20 dijalankan dari terminal, bukan dari Postman.

1. Kirim request **`T-20 (1) Cek Sesi & Perintah Load Test`**.
2. Buka tab **Visualize** di response. Perintah sudah terisi `sess20_id`.
3. Jalankan dari root proyek:

   ```powershell
   go run ./tools/loadtest -base-url=http://localhost:3000/api/v1 -session-id=<SESS20_ID> -requests=100 -expected-created=20
   ```

   Expected output:

   ```text
   201 Created     : 20 (target: 20)
   409 Conflict    : 80 (target: 80)
   Status Lainnya  : 0
   Network Errors  : 0
   STATUS          : PASS (nol overbooking)
   ```

4. Verifikasi kapasitas:

   ```powershell
   $env:PGPASSWORD="isi_password_postgres_kamu"
   psql -U postgres -d eventseat_db -c "SELECT available_capacity FROM sessions WHERE id=<SESS20_ID>;"
   ```

   Expected: `0`.

5. Verifikasi tidak ada koneksi menggantung:

   ```powershell
   psql -U postgres -d eventseat_db -c "SELECT pid, state, left(query,50) FROM pg_stat_activity WHERE datname='eventseat_db' AND state<>'idle';"
   ```

   Jika worker masih mengirim email (`MAILER_DELAY_MS=1500`), tunggu ±5–7 detik lalu ulangi.

6. Set collection variable `loadtest_done` = `true`, lalu kirim **`T-20 (2) Cek Kapasitas Setelah Load Test`** untuk assertion kuota `0`.

> Tool load test membaca `.env` otomatis. Kalau `JWT_SECRET` tidak terbaca, jalankan dengan `-jwt-secret="<JWT_SECRET dari .env>"` atau pastikan perintah dijalankan dari root proyek.

---

## 6. Troubleshooting

| Gejala | Penyebab umum | Solusi |
|---|---|---|
| `401 UNAUTHORIZED` | Token kosong/kedaluwarsa | Jalankan ulang folder `00` |
| `403 FORBIDDEN` di request admin | `admin_uji` belum ber-role admin | Jalankan `postman/bootstrap-admin.sql` |
| `429 RATE_LIMIT_EXCEEDED` | Login lebih dari 5×/menit | Tunggu ±60 detik |
| `409 ALREADY_REGISTERED` di T-15 | Data lama masih aktif | Pastikan memakai event/sesi baru dari folder `01`; koleksi membuat event baru setiap run |
| `406 NOT_ACCEPTABLE` di T-19 JSON/CSV | Header `Accept` salah | Gunakan request yang sudah disediakan |
| `T-20` gagal `register user` | Redis/rate limit/`JWT_SECRET` | Pastikan server `-role=all`, Redis aktif, dan jalankan dari root proyek |
| `500` pada `PATCH /users/:id` | Server memakai versi kode lama | Jalankan branch/kode terbaru yang memuat Stage 3 |

---

## 7. Regenerasi & validasi koleksi

Koleksi JSON dihasilkan oleh skrip `postman/generate-collection.js`. Jika perlu mengubah request/assertion, edit skrip lalu jalankan:

```powershell
node postman/generate-collection.js
```

Validasi otomatis (server harus berjalan):

```powershell
npx --yes newman run postman/EventSeat-Contributor1.postman_collection.json --delay-request 100
```

Status terakhir: **52 request, 149 assertion, 0 gagal**, dan lolos dua kali berturut-turut (aman diulang).

---

## 8. Catatan perilaku kode

- `PATCH /users/:id` dengan body `{}` mengembalikan **400 `EMPTY_PATCH`** (bukan 422).
- `PATCH /users/:id` dengan `username: ""` mengembalikan **422 `VALIDATION_ERROR`** dan field `username`.
- `DELETE /users/:id` untuk akun sendiri mengembalikan **403 `FORBIDDEN`**.
- `PATCH /users/:id/role` untuk akun sendiri mengembalikan **422 `SELF_ROLE_CHANGE_FORBIDDEN`**.
- Registrasi kedua pada sesi yang sama saat tiket masih aktif: **409 `ALREADY_REGISTERED`**.
- Registrasi ke event draft: **409 `EVENT_NOT_OPEN`**.
- Check-in ganda: **409 `TICKET_ALREADY_CHECKED_IN`**.
- `Accept: application/xml` pada peserta: **406 `NOT_ACCEPTABLE`**.
