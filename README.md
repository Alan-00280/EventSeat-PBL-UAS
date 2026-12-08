# EventSeat

Backend REST API untuk mengelola acara kampus, sesi, pendaftaran dan tiket, check-in, ulasan peserta, serta notifikasi latar belakang. Implementasi menggunakan Go 1.26.5, Fiber v2, PostgreSQL, MongoDB, Redis, dan Asynq.

## Fitur yang tersedia

- Registrasi akun, login, access token JWT, rotasi refresh token, logout, dan profil pengguna.
- Manajemen pengguna dengan role-based access control (RBAC).
- Manajemen acara dan sesi, termasuk validasi jadwal, kapasitas, dan optimistic locking untuk pembaruan sesi.
- Registrasi sesi, daftar ulang setelah pembatalan, pemindahan sesi, tiket, check-in, serta ekspor daftar peserta sebagai JSON atau CSV.
- Ulasan sesi dan statistik rating di MongoDB. Ulasan hanya dapat dibuat peserta yang sudah check-in.
- Transactional outbox di PostgreSQL dan pemrosesan notifikasi melalui Redis/Asynq.
- Log aktivitas di MongoDB, health check, dan dokumentasi Swagger yang dapat diaktifkan lewat konfigurasi.

Mailer yang digunakan worker saat ini adalah `LogMailer`: pengiriman disimulasikan dan dicatat ke log aplikasi, bukan dikirim melalui SMTP.

## Teknologi dan penyimpanan

- **Bahasa dan HTTP:** Go 1.26.5, Fiber v2.
- **Relasional:** PostgreSQL 16, driver `pgx/v5`.
- **Dokumen:** MongoDB 7, driver `mongo-driver/v2`; digunakan untuk feedback dan log aktivitas.
- **Antrean:** Redis 7 dan Asynq; worker memproses event dari transactional outbox.
- **Autentikasi:** JWT, bcrypt, validasi password terhadap `files/common_password.txt`, dan rate limit pada login.
- **Container lokal:** Docker Compose.

Pembagian data mengikuti implementasi: pengguna, event, sesi, registrasi/tiket, refresh token, outbox, dan catatan notifikasi berada di PostgreSQL; feedback dan activity log berada di MongoDB. Redis menyimpan antrean Asynq.

## Struktur direktori utama

```text
.
├── app/
│   ├── model/          # Model domain dan payload API
│   ├── repository/     # Akses PostgreSQL dan MongoDB
│   └── service/        # Logika bisnis, aturan, relay outbox, dan worker
├── config/             # Environment, Fiber, logger, dan konfigurasi Asynq
├── database/           # Koneksi PostgreSQL dan MongoDB
├── docs/               # Spesifikasi OpenAPI (Swagger)
├── files/              # Kamus password umum
├── helper/             # JWT, validasi, response, mailer simulasi, dan utilitas
├── middleware/         # Autentikasi, otorisasi, CORS, dan logging request
├── migrations/         # Migrasi SQL 001–007
├── postman/            # Koleksi Postman dan panduan penggunaannya
├── route/              # Pendaftaran endpoint API
├── tests/integration/  # Integration test PostgreSQL (build tag integration)
├── tools/loadtest/     # Program uji beban registrasi sesi
├── main.go             # Entrypoint API/worker
└── worker.go           # Inisialisasi relay outbox dan worker Asynq
```

## Prasyarat

Untuk menjalankan keseluruhan layanan, siapkan:

- Go **1.26.5** atau Docker dengan Docker Compose.
- PostgreSQL 16, MongoDB 7, dan Redis 7.
- File `files/common_password.txt`; API membacanya dari `./files/common_password.txt` relatif terhadap working directory, sehingga perintah sebaiknya dijalankan dari root proyek.

API membutuhkan koneksi PostgreSQL dan MongoDB saat startup. Mode worker memakai PostgreSQL dan Redis. Konfigurasi environment tetap memvalidasi nilai MongoDB meski proses dijalankan hanya sebagai worker. Mode `all` menjalankan API dan worker dalam satu proses.

## Menjalankan dengan Docker Compose

1. Salin `.env.example` menjadi `.env`.
2. Isi `DB_PASSWORD`, `DB_NAME`, `MONGO_DB_NAME`, dan `JWT_SECRET` dengan nilai lokal. `JWT_SECRET` harus sedikitnya 32 karakter; nilai contoh di `.env.example` hanya 31 karakter sehingga harus diganti.
3. Dari root proyek jalankan:

   ```bash
   docker compose up --build
   ```

Compose menjalankan PostgreSQL, MongoDB, Redis, API, dan worker. PostgreSQL menjalankan file migrasi yang dipasang dari `migrations/` secara berurutan saat data directory pertama kali dibuat. Inisialisasi otomatis tersebut hanya berlaku untuk volume PostgreSQL yang masih kosong.

Compose memetakan port API container 3000 ke port host 8080, sehingga API tersedia di `http://localhost:8080`. Compose membaca `APP_ENV` dan `SWAGGER_ENABLED` dari `.env`; bila variabel tidak diisi, default Compose adalah `production` dan `false`. Karena `.env.example` menetapkan `APP_ENV=development`, salinan `.env` akan menjalankan Compose dalam mode development; setel `APP_ENV=production` bila ingin mode produksi. Hanya port API yang dipublikasikan ke host; PostgreSQL, MongoDB, dan Redis hanya dapat diakses antar-container.

## Menjalankan secara lokal

1. Jalankan PostgreSQL, MongoDB, dan Redis secara terpisah.
2. Salin `.env.example` menjadi `.env`, lalu isi kredensial dan nilai wajib. `.env.example` sudah menetapkan `APP_PORT=3000`; ubah bila ingin memakai port lain.
3. Buat database PostgreSQL yang namanya sama dengan `DB_NAME` di `.env`. Contoh berikut mengasumsikan `DB_NAME=eventseat_db`:

   ```bash
   createdb -U postgres eventseat_db
   ```

4. Terapkan migrasi SQL tepat satu kali dan dalam urutan berikut:

   ```text
   migrations/001_users.sql
   migrations/002_auth.sql
   migrations/003_user_dummy_seed.sql
   migrations/004_events_and_sessions.sql
   migrations/005_registrations_and_outbox.sql
   migrations/006_registration_user_idx.sql
   migrations/007_outbox_and_notification_indexes.sql
   ```

   Contoh menggunakan `psql`; ganti `eventseat_db` bila `DB_NAME` berbeda:

   ```bash
   psql -U postgres -d eventseat_db -f migrations/001_users.sql
   psql -U postgres -d eventseat_db -f migrations/002_auth.sql
   psql -U postgres -d eventseat_db -f migrations/003_user_dummy_seed.sql
   psql -U postgres -d eventseat_db -f migrations/004_events_and_sessions.sql
   psql -U postgres -d eventseat_db -f migrations/005_registrations_and_outbox.sql
   psql -U postgres -d eventseat_db -f migrations/006_registration_user_idx.sql
   psql -U postgres -d eventseat_db -f migrations/007_outbox_and_notification_indexes.sql
   ```

5. Dari root proyek jalankan salah satu mode berikut:

   ```bash
   go run . -role=api
   go run . -role=worker
   go run . -role=all
   ```

   Tanpa argumen `-role`, program memakai `APP_ROLE`; jika variabel itu juga tidak diisi, mode default-nya adalah `all`. Mode `all` membutuhkan Redis karena menjalankan worker. Mode `api` tetap membutuhkan PostgreSQL dan MongoDB. Pada mode `api`, Redis hanya dipakai endpoint `/admin/queue`; inspector Asynq bersifat lazy, sehingga API dapat menyala tanpa Redis, tetapi endpoint tersebut akan mengembalikan `queue_error`.

### Environment utama

`.env.example` memuat daftar nilai yang lebih lengkap. Variabel yang harus diisi agar `LoadEnv` valid:

| Variabel | Keterangan |
|---|---|
| `DB_USER` | Pengguna PostgreSQL |
| `DB_NAME` | Database PostgreSQL yang sudah dibuat |
| `JWT_SECRET` | Secret JWT, minimum 32 karakter |
| `MONGO_URI` | URI MongoDB |
| `MONGO_DB_NAME` | Nama database MongoDB |

`DB_PASSWORD` tidak divalidasi oleh `LoadEnv`, tetapi nilainya dipakai untuk membentuk DSN PostgreSQL. Nilai `JWT_SECRET` contoh di `.env.example` hanya 31 karakter, sehingga harus diganti sebelum aplikasi dijalankan.

Nilai umum lainnya:

| Variabel | Default kode |
|---|---|
| `APP_ENV` | `development` |
| `APP_HOST` | `0.0.0.0` (didefinisikan; server mendengarkan `:APP_PORT` pada semua interface) |
| `APP_PORT` | `8080` (file `.env.example` menetapkan 3000) |
| `DB_HOST`, `DB_PORT` | `localhost`, `5432` |
| `DB_MAX_CONNS`, `DB_MIN_CONNS` | `20`, `5` |
| `JWT_ACCESS_TTL_MINUTES`, `JWT_REFRESH_TTL_DAYS` | `15m`, `7` hari |
| `REDIS_HOST`, `REDIS_PORT`, `REDIS_DB` | `localhost`, `6379`, `0` |
| `WORKER_CONCURRENCY` | `5`; harus lebih kecil dari `DB_MAX_CONNS` |
| `RELAY_INTERVAL_MS`, `RELAY_BATCH` | `1000`, `100` |
| `SWAGGER_ENABLED` | Aktif secara default kecuali `APP_ENV=production`; `.env.example` menetapkan `false` |

`JWT_ACCESS_TTL_MINUTES` memakai format durasi Go, misalnya `15m` atau `1h`; nilai tanpa satuan tidak diparse dan akan memakai default. `REDIS_ADDR` dapat dipakai sebagai pengganti gabungan `REDIS_HOST` dan `REDIS_PORT`. `APP_ROLE` memilih mode proses (`api`, `worker`, atau `all`). Ganti placeholder `nama_database`, `db_name`, dan `isi_kata_sandi_anda`; `REDIS_PASSWORD` boleh dibiarkan kosong bila Redis tidak memakai password.

## Akun seed

Migrasi `003_user_dummy_seed.sql` membuat akun berikut. Kata sandi semua akun seed adalah `Password123!`.

| Username | Email | Role | Status |
|---|---|---|---|
| `staff_event` | `staff@eventseat.com` | `staff` | Aktif |
| `staff_ticketing` | `ticketing@eventseat.com` | `staff` | Aktif |
| `budi_santoso` | `budi@example.com` | `user` | Aktif |
| `siti_aminah` | `siti@example.com` | `user` | Aktif |
| `user_inactive` | `inactive@example.com` | `user` | Nonaktif |

Migrasi seed tidak membuat akun admin. Jika diperlukan untuk koleksi Postman, `postman/bootstrap-admin.sql` menyiapkan akun admin uji berdasarkan akun seed.

## API

Base path API adalah `/api/v1`. Di luar base path tersebut, `GET /` mengembalikan teks `Hello, World!`. Tabel ini mengikuti route yang terdaftar di `route/route.go`. Kecuali health check dan endpoint yang ditandai publik, endpoint memerlukan header `Authorization: Bearer <access_token>`. Endpoint dengan body (`POST`, `PUT`, `PATCH`) juga mewajibkan `Content-Type: application/json`; jika tidak, respons `415 Unsupported Media Type`.

| Method | Endpoint | Akses |
|---|---|---|
| GET | `/health` | Publik; memeriksa PostgreSQL dan MongoDB |
| POST | `/auth/register` | Publik |
| POST | `/auth/login` | Publik; maksimum 5 percobaan per IP per menit |
| POST | `/auth/refresh` | Publik; merotasi refresh token |
| POST | `/auth/logout` | Publik; mencabut refresh token |
| GET | `/auth/me` | Login |
| GET | `/users` | Admin |
| GET | `/users/:id` | Pemilik akun atau admin |
| PATCH | `/users/:id` | Pemilik akun atau admin |
| DELETE | `/users/:id` | Admin; menghapus akun sendiri ditolak |
| PATCH | `/users/:id/role` | Admin; perubahan role akun sendiri ditolak |
| GET | `/events` | Publik |
| GET | `/events/:id` | Publik |
| POST | `/events` | Staff atau admin |
| PUT | `/events/:id` | Staff atau admin |
| PATCH | `/events/:id` | Staff atau admin |
| DELETE | `/events/:id` | Admin |
| POST | `/events/:id/sessions` | Staff atau admin |
| PATCH | `/sessions/:id` | Staff atau admin |
| DELETE | `/sessions/:id` | Admin |
| POST | `/sessions/:id/register` | Login |
| GET | `/sessions/:id/participants` | Staff atau admin; mendukung JSON dan CSV |
| GET | `/registrations/mine` | Login; riwayat akun sendiri |
| GET | `/registrations/:id` | Pemilik pendaftaran, staff, atau admin |
| POST | `/registrations/:id/move` | Pemilik pendaftaran |
| DELETE | `/registrations/:id` | Pemilik pendaftaran |
| POST | `/checkin` | Staff atau admin |
| GET | `/sessions/:id/feedback` | Publik; mendukung cursor pagination |
| POST | `/sessions/:id/feedback` | Login dan sudah check-in pada sesi |
| GET | `/feedback/stats` | Publik; dapat difilter dengan `event_id` |
| PATCH | `/feedback/:id` | Pemilik ulasan |
| DELETE | `/feedback/:id` | Pemilik ulasan atau admin |
| POST | `/feedback/:id/replies` | Staff atau admin |
| POST | `/feedback/:id/helpful` | Login |
| GET | `/notifications/mine` | Login; riwayat notifikasi sendiri |
| GET | `/admin/queue` | Admin |

Peran yang dikenali: `admin`, `staff`, dan `user`. Aturan akses baris data (misalnya kepemilikan ulasan atau tiket) juga diperiksa oleh service.

Respons sukses JSON memuat `success`, `message`, dan `data` (bila ada); endpoint daftar dapat menambahkan `meta`. Operasi `DELETE` yang berhasil mengembalikan `204 No Content` tanpa body. Respons error memuat `success: false`, `code`, `message`, dan `request_id`; error validasi menambahkan `fields`.

Endpoint peserta memilih `application/json` atau `text/csv` berdasarkan header `Accept`; tanpa header atau dengan `Accept: */*`, format default adalah JSON. Jika tidak ada media type yang didukung pada header `Accept`, responsnya `406 Not Acceptable`.

### Swagger dan Postman

- Swagger UI: `/swagger/index.html`. Handler aktif bila `SWAGGER_ENABLED=true`; bila variabel tidak diisi, default aktif kecuali `APP_ENV=production`. `.env.example` dan Compose menetapkan `false`. File spesifikasi berada di `docs/swagger.yaml` dan `docs/swagger.json`.
- Koleksi Postman dan panduan penggunaan: [postman/README.md](postman/README.md).
- Koleksi: `postman/EventSeat-Contributor1.postman_collection.json`; seluruh variabel disimpan di level collection sehingga cukup satu file untuk diimpor.

## Pengujian

Unit test berada di paket `app/service` dan `helper`, serta dapat dijalankan dengan:

```bash
go test ./...
```

Integration test PostgreSQL menggunakan build tag `integration` dan `TEST_DATABASE_URL`. Nama database wajib berakhiran `_test`; test akan menerapkan migrasi SQL ke database tersebut.

1. Salin `.env.test.example` menjadi `.env.test`.
2. Pastikan PostgreSQL dapat diakses dan database uji dengan suffix `_test` tersedia.
3. Jalankan:

```bash
go test -tags=integration ./tests/integration
```

Test integrasi tidak dijalankan bila `TEST_DATABASE_URL` tidak disetel.

## Informasi akademik

| Kode kelas | Mata kuliah | Semester |
|---|---|---|
| TI-C4 | Pemrograman Backend Lanjut (Praktikum) | 5 |

**Dosen pengampu:** Christiant Dimas Renggana, S.Kom

| Nama | NIM | Peran |
|---|---|---|
| LUTHFI ALAN PERDANA | 434241052 | Git Master & Core Developer |
| MUHAMMAD RAKA RAZZANI | 434241056 | Developer |
| SYIFA AULIA ALIMATUZZAHRA | 434241050 | Developer |
