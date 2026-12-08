/*
 * Generator Postman Collection — EventSeat Contributor 1 (Raka)
 *
 * Cara pakai:
 *   node postman/generate-collection.js
 *
 * Hasil:
 *   postman/EventSeat-Contributor1.postman_collection.json
 *
 * Semua variabel disimpan di level collection supaya cukup satu file import.
 */

const fs = require("fs");
const path = require("path");

function header(key, value) {
  return { key, value, type: "text" };
}

const JSON_HEADERS = [
  header("Content-Type", "application/json"),
  header("Accept", "application/json"),
];
const GET_HEADERS = [header("Accept", "application/json")];
const CSV_HEADERS = [header("Accept", "text/csv")];

function url(pathname) {
  return {
    raw: `{{baseUrl}}/${pathname}`,
    host: ["{{baseUrl}}"],
    path: pathname.split("/"),
  };
}

function request(name, method, pathname, opts = {}) {
  const req = {
    method,
    header: opts.headers || GET_HEADERS,
    url: url(pathname),
    description: opts.description || "",
  };

  if (opts.auth) {
    req.auth = {
      type: "bearer",
      bearer: [{ key: "token", value: opts.auth, type: "string" }],
    };
  }

  if (opts.body !== undefined) {
    req.body = {
      mode: "raw",
      raw:
        typeof opts.body === "string"
          ? opts.body
          : JSON.stringify(opts.body, null, 2),
      options: { raw: { language: "json" } },
    };
  }

  const item = { name, request: req, response: [] };

  const events = [];
  if (opts.preRequest) {
    events.push({
      listen: "prerequest",
      script: { type: "text/javascript", exec: opts.preRequest },
    });
  }
  if (opts.tests) {
    events.push({
      listen: "test",
      script: { type: "text/javascript", exec: opts.tests },
    });
  }
  if (events.length > 0) {
    item.event = events;
  }

  return item;
}

function folder(name, description, item) {
  return { name, description, item };
}

/* ------------------------------------------------------------------ */
/* Test script helpers                                                */
/* ------------------------------------------------------------------ */

function loginTests(tokenVar) {
  return [
    "const body = pm.response.json();",
    "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
    "pm.test('Login sukses dan token diterima', () => {",
    "  pm.expect(body.success).to.eql(true);",
    "  pm.expect(body.data.access_token).to.be.a('string').and.not.empty;",
    "  pm.expect(body.data.token_type).to.eql('Bearer');",
    "  pm.expect(body.data.expired_in).to.be.above(0);",
    "});",
    `pm.collectionVariables.set('${tokenVar}', body.data.access_token);`,
  ];
}

function meTests(idVar, role, extra = []) {
  return [
    "const body = pm.response.json();",
    "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
    `pm.test('Role sesuai: ${role}', () => pm.expect(body.data.user.role).to.eql('${role}'));`,
    `pm.collectionVariables.set('${idVar}', String(body.data.user.id));`,
    ...extra,
  ];
}

function errorTests(status, code, messageIncludes) {
  const lines = [
    `pm.test('Status ${status}', () => pm.response.to.have.status(${status}));`,
    "const body = pm.response.json();",
    "pm.test('success bernilai false', () => pm.expect(body.success).to.eql(false));",
    `pm.test('Kode error ${code}', () => pm.expect(body.code).to.eql('${code}'));`,
  ];
  if (messageIncludes) {
    lines.push(
      `pm.test('Pesan error sesuai', () => pm.expect(body.message).to.include('${messageIncludes}'));`
    );
  }
  return lines;
}

function createdTests(idVar, extra = []) {
  return [
    "const body = pm.response.json();",
    "pm.test('Status 201 Created', () => pm.response.to.have.status(201));",
    "pm.test('Respons sukses', () => pm.expect(body.success).to.eql(true));",
    `pm.collectionVariables.set('${idVar}', String(body.data.id));`,
    ...extra,
  ];
}

function eventDetailCapacityTests(checks) {
  const lines = ["const body = pm.response.json();"];
  lines.push("pm.test('Status 200 OK', () => pm.response.to.have.status(200));");
  for (const [varName, expected, label] of checks) {
    lines.push(
      `const s_${varName} = body.data.sessions.find(x => x.id === Number(pm.collectionVariables.get('${varName}')));`
    );
    lines.push(
      `pm.test('${label}', () => { pm.expect(s_${varName}, 'sesi harus ditemukan').to.exist; pm.expect(s_${varName}.available_capacity).to.eql(${expected}); });`
    );
  }
  return lines;
}

/* ------------------------------------------------------------------ */
/* Collection                                                         */
/* ------------------------------------------------------------------ */

const collectionVariables = [
  { key: "baseUrl", value: "http://localhost:3000/api/v1", type: "string" },
  { key: "TOKEN_ADMIN", value: "", type: "string" },
  { key: "TOKEN_STAFF", value: "", type: "string" },
  { key: "TOKEN_USER", value: "", type: "string" },
  { key: "TOKEN_SITI", value: "", type: "string" },
  { key: "id_admin", value: "", type: "string" },
  { key: "id_staff", value: "", type: "string" },
  { key: "id_budi", value: "", type: "string" },
  { key: "id_siti", value: "", type: "string" },
  { key: "id_dummy", value: "", type: "string" },
  { key: "draft_ev_id", value: "", type: "string" },
  { key: "draft_sess_id", value: "", type: "string" },
  { key: "open_ev_id", value: "", type: "string" },
  { key: "sess1_id", value: "", type: "string" },
  { key: "sess2_id", value: "", type: "string" },
  { key: "sess1_version", value: "", type: "string" },
  { key: "sess2_version", value: "", type: "string" },
  { key: "lt_ev_id", value: "", type: "string" },
  { key: "sess20_id", value: "", type: "string" },
  { key: "sched_draft_start", value: "", type: "string" },
  { key: "sched_draft_end", value: "", type: "string" },
  { key: "sched_s1_start", value: "", type: "string" },
  { key: "sched_s1_end", value: "", type: "string" },
  { key: "sched_s2_start", value: "", type: "string" },
  { key: "sched_s2_end", value: "", type: "string" },
  { key: "sched_s20_start", value: "", type: "string" },
  { key: "sched_s20_end", value: "", type: "string" },
  { key: "reg_id", value: "", type: "string" },
  { key: "reg_id_budi", value: "", type: "string" },
  { key: "ticket_code_budi", value: "", type: "string" },
  { key: "loadtest_done", value: "false", type: "string" },
  { key: "loadtest_command", value: "", type: "string" },
];

const collectionDescription = `# EventSeat — Contributor 1 (Raka) · Paket C & E

Koleksi ini **siap dipakai setelah satu kali import**. Semua variabel disimpan di level **collection**, jadi tidak perlu import environment terpisah.

## Urutan menjalankan
Jalankan folder secara berurutan:

1. \`00 · Persiapan, Login & Profil\`
2. \`01 · Bootstrap Paket D\`
3. \`02 · T-08 RBAC & Ownership\`
4. \`03 · T-09 PATCH, Role & Delete\`
5. \`04 · T-15 Registrasi & Riwayat\`
6. \`05 · T-16 Soft Cancel & Daftar Ulang\`
7. \`06 · T-17 Pindah Sesi\`
8. \`07 · T-18 Check-in\`
9. \`08 · T-19 Ekspor Peserta\`
10. \`09 · T-20 Load Test (Terminal)\`

Cara tercepat: buka **Collection Runner** → pilih koleksi ini → **Run**. Semua token dan ID akan terisi otomatis.

## Prasyarat
- PostgreSQL, MongoDB, dan Redis berjalan.
- Migrasi \`001\`–\`007\` sudah diterapkan ke database \`eventseat_db\`.
- Akun \`admin_uji\` sudah ada. Jika belum, jalankan \`postman/bootstrap-admin.sql\` (atau SQL di README).
- Server berjalan dari root proyek: \`go run . -role=all\`.
- \`baseUrl\` default: \`http://localhost:3000/api/v1\`.

## Catatan penting
- Endpoint login dibatasi **5 percobaan/menit**. Jika menjalankan ulang seluruh koleksi, tunggu ±60 detik agar tidak kena 429.
- T-20 dijalankan dari terminal, bukan dari Postman. Buka request \`T-20 (1)\` lalu lihat tab **Visualize** untuk perintah yang sudah terisi ID sesi.
- Jika server dijalankan dengan \`-role=api\`, worker Redis tidak ikut jalan. Untuk T-20 (load test) gunakan \`-role=all\` atau pastikan Redis aktif.
- Koleksi ini membuat event/sesi baru setiap kali dijalankan. Slot waktu sesi dihitung otomatis dan dibuat unik per run, sehingga aman diulang tanpa bentrok jadwal maupun bentrok dengan registrasi lama.
`;

const items = [];

/* ------------------------------------------------------------------ */
/* 00 — Persiapan, Login & Profil                                     */
/* ------------------------------------------------------------------ */

items.push(
  folder(
    "00 · Persiapan, Login & Profil",
    "Cek server, login 4 akun uji, lalu ambil ID user dari /auth/me. Token dan ID disimpan otomatis ke collection variables.",
    [
      request(
        "00.0 Cek Server & Prasyarat Admin",
        "GET",
        "health",
        {
          description: `Memastikan server dan database dapat dijangkau.

Jika akun \`admin_uji\` belum ada, jalankan SQL berikut di PostgreSQL:

\`\`\`sql
INSERT INTO users (username, email, password, role, is_active)
VALUES (
  'admin_uji',
  'admin@eventseat.com',
  (SELECT password FROM users WHERE username = 'staff_event'),
  'admin',
  TRUE
)
ON CONFLICT ((LOWER(username))) DO UPDATE SET role = 'admin';
\`\`\`

Password mengikuti akun \`staff_event\`: \`Password123!\`.`,
          tests: [
            "const body = pm.response.json();",
            "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
            "pm.test('Server dan database sehat', () => pm.expect(body.success).to.eql(true));",
          ],
        }
      ),
      request("00.1 Login Admin (admin_uji)", "POST", "auth/login", {
        headers: JSON_HEADERS,
        body: { username: "admin_uji", password: "Password123!" },
        description: "Menyimpan access_token ke `TOKEN_ADMIN`.",
        tests: loginTests("TOKEN_ADMIN"),
      }),
      request("00.2 Profil Admin (id_admin)", "GET", "auth/me", {
        auth: "{{TOKEN_ADMIN}}",
        headers: GET_HEADERS,
        description: "Menyimpan `data.user.id` ke `id_admin` dan memverifikasi role admin.",
        tests: meTests("id_admin", "admin", [
          "pm.test('Admin punya permission user:list', () => pm.expect(body.data.permissions).to.include('user:list'));",
          "pm.test('Admin punya permission user:delete', () => pm.expect(body.data.permissions).to.include('user:delete'));",
        ]),
      }),
      request("00.3 Login Staff (staff_event)", "POST", "auth/login", {
        headers: JSON_HEADERS,
        body: { username: "staff_event", password: "Password123!" },
        description: "Menyimpan access_token ke `TOKEN_STAFF`.",
        tests: loginTests("TOKEN_STAFF"),
      }),
      request("00.4 Profil Staff (id_staff)", "GET", "auth/me", {
        auth: "{{TOKEN_STAFF}}",
        headers: GET_HEADERS,
        description: "Menyimpan `id_staff` dan memverifikasi role staff.",
        tests: meTests("id_staff", "staff", [
          "pm.test('Staff punya permission check-in', () => pm.expect(body.data.permissions).to.include('registration:checkin'));",
        ]),
      }),
      request("00.5 Login Budi (budi_santoso)", "POST", "auth/login", {
        headers: JSON_HEADERS,
        body: { username: "budi_santoso", password: "Password123!" },
        description: "Menyimpan access_token ke `TOKEN_USER`.",
        tests: loginTests("TOKEN_USER"),
      }),
      request("00.6 Profil Budi (id_budi)", "GET", "auth/me", {
        auth: "{{TOKEN_USER}}",
        headers: GET_HEADERS,
        description: "Menyimpan `id_budi` dan memverifikasi role user.",
        tests: meTests("id_budi", "user"),
      }),
      request("00.7 Login Siti (siti_aminah)", "POST", "auth/login", {
        headers: JSON_HEADERS,
        body: { username: "siti_aminah", password: "Password123!" },
        description: "Menyimpan access_token ke `TOKEN_SITI`.",
        tests: loginTests("TOKEN_SITI"),
      }),
      request("00.8 Profil Siti (id_siti)", "GET", "auth/me", {
        auth: "{{TOKEN_SITI}}",
        headers: GET_HEADERS,
        description: "Menyimpan `id_siti` dan memverifikasi role user.",
        tests: meTests("id_siti", "user"),
      }),
    ]
  )
);

/* ------------------------------------------------------------------ */
/* 01 — Bootstrap Paket D                                             */
/* ------------------------------------------------------------------ */

items.push(
  folder(
    "01 · Bootstrap Paket D",
    "Membuat event dan sesi yang dipakai Paket E. Semua request memakai TOKEN_STAFF. ID event/sesi disimpan otomatis.",
    [
      request("01.1 Buat Event Draft (draft_ev_id)", "POST", "events", {
        auth: "{{TOKEN_STAFF}}",
        headers: JSON_HEADERS,
        body: {
          title: "Event Draft Uji T-15",
          description: "Event berstatus draft untuk uji penolakan pendaftaran",
          venue: "Ruang Sidang 1",
          category: "seminar",
          status: "draft",
        },
        description: "Membuat event draft. ID disimpan ke `draft_ev_id`.",
        preRequest: [
          "// Slot waktu dibuat unik per run agar tidak bentrok dengan registrasi lama",
          "// milik user uji (aturan BR: jadwal aktif tidak boleh tumpang tindih).",
          "const base = new Date(Date.now() + (400 + Math.floor(Math.random() * 3000)) * 86400000);",
          "function slot(dayOffset, hour, durationHours) {",
          "  const start = new Date(base.getTime() + dayOffset * 86400000);",
          "  start.setUTCHours(hour, 0, 0, 0);",
          "  const end = new Date(start.getTime() + durationHours * 3600000);",
          "  return { start: start.toISOString(), end: end.toISOString() };",
          "}",
          "const draft = slot(0, 2, 2);",
          "const s1 = slot(1, 2, 2);",
          "const s2 = slot(1, 6, 2);",
          "const s20 = slot(2, 2, 3);",
          "pm.collectionVariables.set('sched_draft_start', draft.start);",
          "pm.collectionVariables.set('sched_draft_end', draft.end);",
          "pm.collectionVariables.set('sched_s1_start', s1.start);",
          "pm.collectionVariables.set('sched_s1_end', s1.end);",
          "pm.collectionVariables.set('sched_s2_start', s2.start);",
          "pm.collectionVariables.set('sched_s2_end', s2.end);",
          "pm.collectionVariables.set('sched_s20_start', s20.start);",
          "pm.collectionVariables.set('sched_s20_end', s20.end);",
        ],
        tests: createdTests("draft_ev_id", [
          "pm.test('Status event = draft', () => pm.expect(body.data.status).to.eql('draft'));",
        ]),
      }),
      request(
        "01.2 Buat Sesi Draft (draft_sess_id)",
        "POST",
        "events/{{draft_ev_id}}/sessions",
        {
          auth: "{{TOKEN_STAFF}}",
          headers: JSON_HEADERS,
          body: {
            name: "Sesi Draft",
            start_time: "{{sched_draft_start}}",
            end_time: "{{sched_draft_end}}",
            total_capacity: 10,
          },
          description: "Membuat sesi pada event draft. ID disimpan ke `draft_sess_id`.",
          tests: createdTests("draft_sess_id", [
            "pm.test('Kapasitas awal 10', () => pm.expect(body.data.available_capacity).to.eql(10));",
          ]),
        }
      ),
      request("01.3 Buat Event Open (open_ev_id)", "POST", "events", {
        auth: "{{TOKEN_STAFF}}",
        headers: JSON_HEADERS,
        body: {
          title: "Seminar Backend EventSeat 2026",
          description: "Pengujian Paket E Raka",
          venue: "Aula Garuda Mukti",
          category: "seminar",
          status: "open",
        },
        description: "Membuat event open. ID disimpan ke `open_ev_id`.",
        tests: createdTests("open_ev_id", [
          "pm.test('Status event = open', () => pm.expect(body.data.status).to.eql('open'));",
        ]),
      }),
      request(
        "01.4 Buat Sesi 1 Pagi (sess1_id)",
        "POST",
        "events/{{open_ev_id}}/sessions",
        {
          auth: "{{TOKEN_STAFF}}",
          headers: JSON_HEADERS,
          body: {
            name: "Sesi 1 Pagi",
            start_time: "{{sched_s1_start}}",
            end_time: "{{sched_s1_end}}",
            total_capacity: 5,
          },
          description: "Sesi pertama untuk registrasi, cancel, dan re-register.",
          tests: createdTests("sess1_id", [
            "pm.collectionVariables.set('sess1_version', String(body.data.version));",
            "pm.test('Kapasitas awal 5', () => pm.expect(body.data.available_capacity).to.eql(5));",
          ]),
        }
      ),
      request(
        "01.5 Buat Sesi 2 Siang (sess2_id)",
        "POST",
        "events/{{open_ev_id}}/sessions",
        {
          auth: "{{TOKEN_STAFF}}",
          headers: JSON_HEADERS,
          body: {
            name: "Sesi 2 Siang",
            start_time: "{{sched_s2_start}}",
            end_time: "{{sched_s2_end}}",
            total_capacity: 5,
          },
          description: "Sesi tujuan untuk uji pindah sesi dan ekspor peserta.",
          tests: createdTests("sess2_id", [
            "pm.collectionVariables.set('sess2_version', String(body.data.version));",
            "pm.test('Kapasitas awal 5', () => pm.expect(body.data.available_capacity).to.eql(5));",
          ]),
        }
      ),
      request("01.6 Buat Event Load Test (lt_ev_id)", "POST", "events", {
        auth: "{{TOKEN_STAFF}}",
        headers: JSON_HEADERS,
        body: {
          title: "Konferensi Load Test EventSeat",
          description: "Event khusus uji konkurensi 100 vs 20",
          venue: "Auditorium Utama",
          category: "kompetisi",
          status: "open",
        },
        description: "Event khusus T-20. ID disimpan ke `lt_ev_id`.",
        tests: createdTests("lt_ev_id", [
          "pm.test('Status event = open', () => pm.expect(body.data.status).to.eql('open'));",
        ]),
      }),
      request(
        "01.7 Buat Sesi 20 Kursi (sess20_id)",
        "POST",
        "events/{{lt_ev_id}}/sessions",
        {
          auth: "{{TOKEN_STAFF}}",
          headers: JSON_HEADERS,
          body: {
            name: "Sesi Konkurensi 20 Kursi",
            start_time: "{{sched_s20_start}}",
            end_time: "{{sched_s20_end}}",
            total_capacity: 20,
          },
          description: "Sesi kapasitas 20 untuk T-20. ID disimpan ke `sess20_id`.",
          tests: createdTests("sess20_id", [
            "pm.test('Kapasitas awal 20', () => pm.expect(body.data.available_capacity).to.eql(20));",
          ]),
        }
      ),
    ]
  )
);

/* ------------------------------------------------------------------ */
/* 02 — T-08                                                          */
/* ------------------------------------------------------------------ */

items.push(
  folder(
    "02 · T-08 RBAC & Ownership",
    "Matriks RBAC dan ownership endpoint /users. Expected: admin 200, staff/user 403, pemilik 200, bukan pemilik 403.",
    [
      request("T-08 (1a) Admin GET /users → 200", "GET", "users", {
        auth: "{{TOKEN_ADMIN}}",
        headers: GET_HEADERS,
        description: "Admin memiliki `user:list`. Respons harus 200 dan memuat meta pagination.",
        tests: [
          "const body = pm.response.json();",
          "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
          "pm.test('Data user berupa array', () => { pm.expect(body.success).to.eql(true); pm.expect(body.data).to.be.an('array').that.is.not.empty; });",
          "pm.test('Meta pagination tersedia', () => { pm.expect(body.meta).to.be.an('object'); pm.expect(body.meta.total).to.be.at.least(5); pm.expect(body.meta.page).to.eql(1); pm.expect(body.meta.limit).to.be.above(0); });",
        ],
      }),
      request("T-08 (1b) Staff GET /users → 403", "GET", "users", {
        auth: "{{TOKEN_STAFF}}",
        headers: GET_HEADERS,
        description: "Staff tidak punya `user:list`.",
        tests: errorTests(403, "FORBIDDEN"),
      }),
      request("T-08 (1c) User GET /users → 403", "GET", "users", {
        auth: "{{TOKEN_USER}}",
        headers: GET_HEADERS,
        description: "User biasa tidak punya `user:list`.",
        tests: errorTests(403, "FORBIDDEN"),
      }),
      request("T-08 (2) Budi GET profil sendiri → 200", "GET", "users/{{id_budi}}", {
        auth: "{{TOKEN_USER}}",
        headers: GET_HEADERS,
        description: "Ownership check mengizinkan user membaca profilnya sendiri.",
        tests: [
          "const body = pm.response.json();",
          "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
          "pm.test('Profil milik Budi', () => { pm.expect(body.data.id).to.eql(Number(pm.collectionVariables.get('id_budi'))); pm.expect(body.data.username).to.eql('budi_santoso'); pm.expect(body.data.role).to.eql('user'); });",
        ],
      }),
      request("T-08 (3a) Budi GET profil Siti → 403", "GET", "users/{{id_siti}}", {
        auth: "{{TOKEN_USER}}",
        headers: GET_HEADERS,
        description: "Budi bukan pemilik resource dan tidak punya `user:read:any`.",
        tests: errorTests(403, "FORBIDDEN", "hak akses"),
      }),
      request("T-08 (3b) Staff GET profil Siti → 403", "GET", "users/{{id_siti}}", {
        auth: "{{TOKEN_STAFF}}",
        headers: GET_HEADERS,
        description: "Staff bukan pemilik resource dan tidak punya `user:read:any`.",
        tests: errorTests(403, "FORBIDDEN", "hak akses"),
      }),
    ]
  )
);

/* ------------------------------------------------------------------ */
/* 03 — T-09                                                          */
/* ------------------------------------------------------------------ */

items.push(
  folder(
    "03 · T-09 PATCH, Role & Delete",
    "Uji PATCH pointer, EMPTY_PATCH, validasi, proteksi self-role/self-delete, dan alur register dummy → ubah role → hapus.",
    [
      request("T-09 (1a) Budi PATCH {} → 400 EMPTY_PATCH", "PATCH", "users/{{id_budi}}", {
        auth: "{{TOKEN_USER}}",
        headers: JSON_HEADERS,
        body: {},
        description: "Body `{}` harus ditolak sebagai EMPTY_PATCH.",
        tests: errorTests(400, "EMPTY_PATCH", "minimal satu field"),
      }),
      request(
        "T-09 (1b) Budi PATCH username kosong → 422",
        "PATCH",
        "users/{{id_budi}}",
        {
          auth: "{{TOKEN_USER}}",
          headers: JSON_HEADERS,
          body: { username: "" },
          description: "Field username kosong harus menghasilkan VALIDATION_ERROR dengan field `username`.",
          tests: [
            "pm.test('Status 422 Unprocessable Entity', () => pm.response.to.have.status(422));",
            "const body = pm.response.json();",
            "pm.test('Kode VALIDATION_ERROR', () => pm.expect(body.code).to.eql('VALIDATION_ERROR'));",
            "pm.test('Field username disebut', () => pm.expect(body.fields.some(f => f.field === 'username')).to.eql(true));",
          ],
        }
      ),
      request(
        "T-09 (1c) Budi PATCH email valid → 200",
        "PATCH",
        "users/{{id_budi}}",
        {
          auth: "{{TOKEN_USER}}",
          headers: JSON_HEADERS,
          body: { email: "budi.baru@example.com" },
          description: "PATCH satu field harus berhasil dan hanya mengubah field tersebut.",
          tests: [
            "const body = pm.response.json();",
            "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
            "pm.test('Email diperbarui', () => { pm.expect(body.success).to.eql(true); pm.expect(body.data.email).to.eql('budi.baru@example.com'); pm.expect(body.data.username).to.eql('budi_santoso'); });",
          ],
        }
      ),
      request(
        "T-09 (2) Admin ubah role sendiri → 422",
        "PATCH",
        "users/{{id_admin}}/role",
        {
          auth: "{{TOKEN_ADMIN}}",
          headers: JSON_HEADERS,
          body: { role: "user" },
          description: "BR-06: admin tidak boleh menurunkan role akunnya sendiri.",
          tests: errorTests(422, "SELF_ROLE_CHANGE_FORBIDDEN", "role akun sendiri"),
        }
      ),
      request("T-09 (3) Admin hapus akun sendiri → 403", "DELETE", "users/{{id_admin}}", {
        auth: "{{TOKEN_ADMIN}}",
        headers: GET_HEADERS,
        description: "BR-06: admin tidak boleh menghapus akunnya sendiri.",
        tests: errorTests(403, "FORBIDDEN", "tidak diperbolehkan menghapus akun sendiri"),
      }),
      request("T-09 (4a) Register dummy → 201", "POST", "auth/register", {
        headers: JSON_HEADERS,
        body: {
          username: "dummy_uji_{{$timestamp}}_{{$randomInt}}",
          email: "dummy_uji_{{$timestamp}}_{{$randomInt}}@example.com",
          password: "Password123!",
        },
        description:
          "Membuat user dummy unik per run. Username memakai dynamic variable Postman agar aman diulang. ID disimpan ke `id_dummy`.",
        tests: [
          "const body = pm.response.json();",
          "pm.test('Status 201 Created', () => pm.response.to.have.status(201));",
          "pm.test('Dummy user dibuat', () => { pm.expect(body.data.id).to.be.a('number'); pm.expect(body.data.username).to.include('dummy_uji_'); pm.expect(body.data.role).to.eql('user'); });",
          "pm.collectionVariables.set('id_dummy', String(body.data.id));",
        ],
      }),
      request(
        "T-09 (4b) Admin ubah role dummy → 200",
        "PATCH",
        "users/{{id_dummy}}/role",
        {
          auth: "{{TOKEN_ADMIN}}",
          headers: JSON_HEADERS,
          body: { role: "staff" },
          description: "Admin mengubah role user dummy menjadi staff.",
          tests: [
            "const body = pm.response.json();",
            "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
            "pm.test('Role dummy menjadi staff', () => pm.expect(body.data.role).to.eql('staff'));",
          ],
        }
      ),
      request("T-09 (4c) Admin hapus dummy → 204", "DELETE", "users/{{id_dummy}}", {
        auth: "{{TOKEN_ADMIN}}",
        headers: GET_HEADERS,
        description: "Dummy user tidak punya referensi event/pendaftaran, sehingga boleh dihapus fisik.",
        tests: [
          "pm.test('Status 204 No Content', () => pm.response.to.have.status(204));",
          "pm.test('Body kosong', () => pm.expect(pm.response.text()).to.eql(''));",
        ],
      }),
    ]
  )
);

/* ------------------------------------------------------------------ */
/* 04 — T-15                                                          */
/* ------------------------------------------------------------------ */

items.push(
  folder(
    "04 · T-15 Registrasi & Riwayat",
    "Pendaftaran sesi atomik, pengurangan kuota, duplikasi, riwayat, ownership tiket, dan penolakan event draft.",
    [
      request("T-15 (1) Budi daftar Sesi 1 → 201", "POST", "sessions/{{sess1_id}}/register", {
        auth: "{{TOKEN_USER}}",
        headers: GET_HEADERS,
        description: "Mendaftarkan Budi ke Sesi 1. ID registrasi disimpan ke `reg_id`.",
        tests: [
          "const body = pm.response.json();",
          "pm.test('Status 201 Created', () => pm.response.to.have.status(201));",
          "pm.test('Tiket aktif dan kode terbentuk', () => { pm.expect(body.data.status).to.eql('active'); pm.expect(body.data.ticket_code).to.match(/^TCK-/); pm.expect(body.data.session_id).to.eql(Number(pm.collectionVariables.get('sess1_id'))); });",
          "pm.test('Header Location mengarah ke registrasi', () => pm.expect(pm.response.headers.get('Location')).to.include('/registrations/'));",
          "pm.collectionVariables.set('reg_id', String(body.data.id));",
        ],
      }),
      request("T-15 (1b) Cek kuota Sesi 1 → 4", "GET", "events/{{open_ev_id}}", {
        headers: GET_HEADERS,
        description: "available_capacity Sesi 1 harus berkurang dari 5 menjadi 4.",
        tests: eventDetailCapacityTests([["sess1_id", 4, "Kuota Sesi 1 berkurang menjadi 4"]]),
      }),
      request("T-15 (2) Daftar ulang saat aktif → 409", "POST", "sessions/{{sess1_id}}/register", {
        auth: "{{TOKEN_USER}}",
        headers: GET_HEADERS,
        description: "Mendaftar dua kali pada sesi yang sama harus ditolak.",
        tests: errorTests(409, "ALREADY_REGISTERED", "sudah terdaftar aktif"),
      }),
      request("T-15 (3a) Riwayat /registrations/mine → 200", "GET", "registrations/mine", {
        auth: "{{TOKEN_USER}}",
        headers: GET_HEADERS,
        description: "Riwayat harus memuat registrasi yang baru dibuat.",
        tests: [
          "const body = pm.response.json();",
          "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
          "pm.test('Registrasi baru ada di riwayat', () => { const id = Number(pm.collectionVariables.get('reg_id')); pm.expect(body.data.some(r => r.id === id)).to.eql(true); });",
        ],
      }),
      request("T-15 (3b) Budi akses tiket sendiri → 200", "GET", "registrations/{{reg_id}}", {
        auth: "{{TOKEN_USER}}",
        headers: GET_HEADERS,
        description: "Pemilik tiket boleh membaca detail tiketnya.",
        tests: [
          "const body = pm.response.json();",
          "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
          "pm.test('Tiket milik Budi', () => { pm.expect(body.data.id).to.eql(Number(pm.collectionVariables.get('reg_id'))); pm.expect(body.data.user_id).to.eql(Number(pm.collectionVariables.get('id_budi'))); });",
        ],
      }),
      request("T-15 (3c) Siti akses tiket Budi → 403", "GET", "registrations/{{reg_id}}", {
        auth: "{{TOKEN_SITI}}",
        headers: GET_HEADERS,
        description: "Siti bukan pemilik tiket dan tidak punya `registration:read:any`.",
        tests: errorTests(403, "FORBIDDEN", "hak akses"),
      }),
      request("T-15 (3d) Staff akses tiket Budi → 200", "GET", "registrations/{{reg_id}}", {
        auth: "{{TOKEN_STAFF}}",
        headers: GET_HEADERS,
        description: "Staff punya `registration:read:any`, sehingga boleh membaca tiket peserta.",
        tests: [
          "const body = pm.response.json();",
          "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
          "pm.test('Staff melihat tiket Budi', () => pm.expect(body.data.user_id).to.eql(Number(pm.collectionVariables.get('id_budi'))));",
        ],
      }),
      request("T-15 (4) Daftar event draft → 409 EVENT_NOT_OPEN", "POST", "sessions/{{draft_sess_id}}/register", {
        auth: "{{TOKEN_USER}}",
        headers: GET_HEADERS,
        description: "Pendaftaran hanya boleh untuk event berstatus open.",
        tests: errorTests(409, "EVENT_NOT_OPEN", "event yang berstatus open"),
      }),
    ]
  )
);

/* ------------------------------------------------------------------ */
/* 05 — T-16                                                          */
/* ------------------------------------------------------------------ */

items.push(
  folder(
    "05 · T-16 Soft Cancel & Daftar Ulang",
    "Cancellation mengembalikan kuota, lalu partial unique index mengizinkan pendaftaran ulang pada sesi yang sama.",
    [
      request("T-16 (1) Budi batalkan tiket → 204", "DELETE", "registrations/{{reg_id}}", {
        auth: "{{TOKEN_USER}}",
        headers: GET_HEADERS,
        description: "Soft cancellation: status tiket menjadi cancelled, bukan dihapus fisik.",
        tests: [
          "pm.test('Status 204 No Content', () => pm.response.to.have.status(204));",
          "pm.test('Body kosong', () => pm.expect(pm.response.text()).to.eql(''));",
        ],
      }),
      request("T-16 (2) Kuota Sesi 1 pulih → 5", "GET", "events/{{open_ev_id}}", {
        headers: GET_HEADERS,
        description: "Setelah cancel, available_capacity Sesi 1 harus kembali 5.",
        tests: eventDetailCapacityTests([["sess1_id", 5, "Kuota Sesi 1 pulih menjadi 5"]]),
      }),
      request("T-16 (3) Budi daftar ulang → 201", "POST", "sessions/{{sess1_id}}/register", {
        auth: "{{TOKEN_USER}}",
        headers: GET_HEADERS,
        description: "Partial unique index mengizinkan registrasi baru setelah tiket lama cancelled. ID baru disimpan ke `reg_id_budi` dan kodenya ke `ticket_code_budi`.",
        tests: [
          "const body = pm.response.json();",
          "pm.test('Status 201 Created', () => pm.response.to.have.status(201));",
          "pm.test('Registrasi baru berbeda dari yang lama', () => { pm.expect(body.data.id).to.not.eql(Number(pm.collectionVariables.get('reg_id'))); pm.expect(body.data.status).to.eql('active'); });",
          "pm.collectionVariables.set('reg_id_budi', String(body.data.id));",
          "pm.collectionVariables.set('ticket_code_budi', body.data.ticket_code);",
        ],
      }),
    ]
  )
);

/* ------------------------------------------------------------------ */
/* 06 — T-17                                                          */
/* ------------------------------------------------------------------ */

items.push(
  folder(
    "06 · T-17 Pindah Sesi",
    "Uji ownership pada /registrations/:id/move, lalu pastikan kuota kedua sesi berubah konsisten.",
    [
      request(
        "T-17 (1) Siti pindah tiket Budi → 403",
        "POST",
        "registrations/{{reg_id_budi}}/move",
        {
          auth: "{{TOKEN_SITI}}",
          headers: JSON_HEADERS,
          body: '{\n  "target_session_id": {{sess2_id}}\n}',
          description: "Siti bukan pemilik tiket, sehingga tidak boleh memindahkan sesi.",
          tests: errorTests(403, "FORBIDDEN", "hak akses"),
        }
      ),
      request(
        "T-17 (2) Budi pindah ke Sesi 2 → 200",
        "POST",
        "registrations/{{reg_id_budi}}/move",
        {
          auth: "{{TOKEN_USER}}",
          headers: JSON_HEADERS,
          body: '{\n  "target_session_id": {{sess2_id}}\n}',
          description: "Pemilik sah memindahkan tiket dari Sesi 1 ke Sesi 2.",
          tests: [
            "const body = pm.response.json();",
            "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
            "pm.test('session_id berpindah ke Sesi 2', () => { pm.expect(body.data.id).to.eql(Number(pm.collectionVariables.get('reg_id_budi'))); pm.expect(body.data.session_id).to.eql(Number(pm.collectionVariables.get('sess2_id'))); });",
          ],
        }
      ),
      request("T-17 (3) Kuota Sesi 1=5, Sesi 2=4", "GET", "events/{{open_ev_id}}", {
        headers: GET_HEADERS,
        description: "Sesi 1 pulih +1 menjadi 5; Sesi 2 berkurang -1 menjadi 4.",
        tests: eventDetailCapacityTests([
          ["sess1_id", 5, "Kuota Sesi 1 kembali 5"],
          ["sess2_id", 4, "Kuota Sesi 2 berkurang menjadi 4"],
        ]),
      }),
    ]
  )
);

/* ------------------------------------------------------------------ */
/* 07 — T-18                                                          */
/* ------------------------------------------------------------------ */

items.push(
  folder(
    "07 · T-18 Check-in",
    "User biasa ditolak, staff dapat check-in, dan scan ganda ditolak 409.",
    [
      request("T-18 (1) Budi coba check-in → 403", "POST", "checkin", {
        auth: "{{TOKEN_USER}}",
        headers: JSON_HEADERS,
        body: { ticket_code: "{{ticket_code_budi}}" },
        description: "Endpoint check-in membutuhkan permission `registration:checkin`.",
        tests: errorTests(403, "FORBIDDEN"),
      }),
      request("T-18 (2) Staff check-in pertama → 200", "POST", "checkin", {
        auth: "{{TOKEN_STAFF}}",
        headers: JSON_HEADERS,
        body: { ticket_code: "{{ticket_code_budi}}" },
        description: "Check-in pertama harus berhasil dan mengisi checked_in_at.",
        tests: [
          "const body = pm.response.json();",
          "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
          "pm.test('Tiket berstatus checked_in', () => { pm.expect(body.data.status).to.eql('checked_in'); pm.expect(body.data.checked_in_at).to.be.a('string').and.not.empty; });",
          "pm.test('Kode tiket sesuai', () => pm.expect(body.data.ticket_code).to.eql(pm.collectionVariables.get('ticket_code_budi')));",
        ],
      }),
      request("T-18 (3) Staff check-in kedua → 409", "POST", "checkin", {
        auth: "{{TOKEN_STAFF}}",
        headers: JSON_HEADERS,
        body: { ticket_code: "{{ticket_code_budi}}" },
        description: "Scan ganda harus ditolak.",
        tests: errorTests(409, "TICKET_ALREADY_CHECKED_IN", "sudah pernah digunakan"),
      }),
    ]
  )
);

/* ------------------------------------------------------------------ */
/* 08 — T-19                                                          */
/* ------------------------------------------------------------------ */

items.push(
  folder(
    "08 · T-19 Ekspor Peserta",
    "Content negotiation pada /sessions/:id/participants: JSON, CSV, dan 406 untuk format tidak didukung.",
    [
      request("T-19 (1) Peserta JSON → 200", "GET", "sessions/{{sess2_id}}/participants", {
        auth: "{{TOKEN_STAFF}}",
        headers: GET_HEADERS,
        description: "Accept: application/json. Respons memuat peserta Sesi 2.",
        tests: [
          "const body = pm.response.json();",
          "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
          "pm.test('Peserta Budi ada dan sudah checked_in', () => { const ticket = pm.collectionVariables.get('ticket_code_budi'); const row = body.data.find(x => x.ticket_code === ticket); pm.expect(row, 'baris peserta Budi').to.exist; pm.expect(row.status).to.eql('checked_in'); });",
        ],
      }),
      request("T-19 (2) Peserta CSV → 200", "GET", "sessions/{{sess2_id}}/participants", {
        auth: "{{TOKEN_STAFF}}",
        headers: CSV_HEADERS,
        description: "Accept: text/csv. Respons harus berupa attachment CSV dengan header kolom yang benar.",
        tests: [
          "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
          "pm.test('Content-Type text/csv', () => pm.expect(pm.response.headers.get('Content-Type')).to.include('text/csv'));",
          "pm.test('Content-Disposition attachment', () => { const cd = pm.response.headers.get('Content-Disposition'); pm.expect(cd).to.include('attachment'); pm.expect(cd).to.include('.csv'); });",
          "pm.test('Header CSV valid', () => pm.expect(pm.response.text()).to.include('RegistrationID,TicketCode,Username,Email,SessionName,Status,CheckedInAt,RegisteredAt'));",
          "pm.test('Baris tiket Budi ada', () => pm.expect(pm.response.text()).to.include(pm.collectionVariables.get('ticket_code_budi')));",
        ],
      }),
      request("T-19 (3) Accept XML → 406", "GET", "sessions/{{sess2_id}}/participants", {
        auth: "{{TOKEN_STAFF}}",
        headers: [header("Accept", "application/xml")],
        description: "Format selain JSON/CSV harus menghasilkan 406 NOT_ACCEPTABLE.",
        tests: errorTests(406, "NOT_ACCEPTABLE", "format Accept tidak didukung"),
      }),
    ]
  )
);

/* ------------------------------------------------------------------ */
/* 09 — T-20                                                          */
/* ------------------------------------------------------------------ */

const loadtestVisualize = [
  "const body = pm.response.json();",
  "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
  "const target = Number(pm.collectionVariables.get('sess20_id'));",
  "const s = body.data.sessions.find(x => x.id === target);",
  "pm.test('Sesi load test ditemukan', () => pm.expect(s, 'sesi 20 kursi').to.exist);",
  "pm.test('Kapasitas awal 20', () => pm.expect(s.available_capacity).to.eql(20));",
  "const baseUrl = pm.collectionVariables.get('baseUrl');",
  "const cmd = `go run ./tools/loadtest -base-url=${baseUrl} -session-id=${target} -requests=100 -expected-created=20`;",
  "pm.collectionVariables.set('loadtest_command', cmd);",
  "if (pm.visualizer) { pm.visualizer.set('<h3>Perintah T-20</h3><p>Jalankan dari root proyek:</p><pre>' + cmd + '</pre>'); }",
];

const loadtestAfter = [
  "const body = pm.response.json();",
  "pm.test('Status 200 OK', () => pm.response.to.have.status(200));",
  "const target = Number(pm.collectionVariables.get('sess20_id'));",
  "const s = body.data.sessions.find(x => x.id === target);",
  "pm.test('Sesi load test ditemukan', () => pm.expect(s, 'sesi 20 kursi').to.exist);",
  "console.log('available_capacity setelah load test:', s.available_capacity);",
  "pm.test('Kapasitas tidak negatif', () => pm.expect(s.available_capacity).to.be.at.least(0));",
  "if (pm.collectionVariables.get('loadtest_done') === 'true') { pm.test('Kuota habis tepat 0', () => pm.expect(s.available_capacity).to.eql(0)); }",
];

items.push(
  folder(
    "09 · T-20 Load Test (Terminal)",
    `T-20 tidak bisa dijalankan sebagai request HTTP biasa. Folder ini menyiapkan sesi 20 kursi dan menampilkan perintah terminal yang sudah terisi ID sesi.

## Langkah
1. Kirim \`T-20 (1)\`, buka tab **Visualize**, salin perintahnya.
2. Jalankan dari root proyek:
   \`\`\`powershell
   go run ./tools/loadtest -base-url=http://localhost:3000/api/v1 -session-id=<SESS20_ID> -requests=100 -expected-created=20
   \`\`\`
3. Verifikasi kapasitas:
   \`\`\`powershell
   $env:PGPASSWORD="isi_password_postgres_kamu"
   psql -U postgres -d eventseat_db -c "SELECT available_capacity FROM sessions WHERE id=<SESS20_ID>;"
   \`\`\`
   Expected: \`0\`.
4. Verifikasi tidak ada koneksi menggantung:
   \`\`\`powershell
   psql -U postgres -d eventseat_db -c "SELECT pid, state, left(query,50) FROM pg_stat_activity WHERE datname='eventseat_db' AND state<>'idle';"
   \`\`\`
   Jika worker masih mengirim email (\`MAILER_DELAY_MS=1500\`), tunggu ±5–7 detik lalu ulangi.
5. Set collection variable \`loadtest_done\` = \`true\`, lalu kirim \`T-20 (2)\` untuk assertion kuota 0.`,
    [
      request("T-20 (1) Cek Sesi & Perintah Load Test", "GET", "events/{{lt_ev_id}}", {
        headers: GET_HEADERS,
        description:
          "Memastikan sesi load test masih 20 kursi, lalu menampilkan perintah terminal di tab Visualize.",
        tests: loadtestVisualize,
      }),
      request("T-20 (2) Cek Kapasitas Setelah Load Test", "GET", "events/{{lt_ev_id}}", {
        headers: GET_HEADERS,
        description:
          "Set `loadtest_done` = `true` setelah load test selesai untuk mengaktifkan assertion `available_capacity == 0`.",
        tests: loadtestAfter,
      }),
    ]
  )
);

/* ------------------------------------------------------------------ */
/* Write collection                                                   */
/* ------------------------------------------------------------------ */

const collection = {
  info: {
    name: "EventSeat — Contributor 1 (Raka) · Paket C & E",
    description: collectionDescription,
    schema:
      "https://schema.getpostman.com/json/collection/v2.1.0/collection.json",
  },
  item: items,
  variable: collectionVariables,
};

const outDir = path.resolve(__dirname);
const outFile = path.join(
  outDir,
  "EventSeat-Contributor1.postman_collection.json"
);

fs.writeFileSync(outFile, JSON.stringify(collection, null, 2) + "\n", "utf8");
console.log("Collection written to:", outFile);
console.log("Folders:", items.length);
console.log(
  "Requests:",
  items.reduce((sum, f) => sum + f.item.length, 0)
);
