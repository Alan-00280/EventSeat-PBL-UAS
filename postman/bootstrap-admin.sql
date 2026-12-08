-- Prasyarat Postman Collection — EventSeat Contributor 1 (Raka)
--
-- Membuat akun admin_uji dengan password yang sama seperti staff_event
-- (Password123!), lalu menaikkan role-nya menjadi admin.
--
-- Jalankan sekali pada database eventseat_db:
--   psql -U postgres -d eventseat_db -f postman/bootstrap-admin.sql

INSERT INTO users (username, email, password, role, is_active)
VALUES (
    'admin_uji',
    'admin@eventseat.com',
    (SELECT password FROM users WHERE username = 'staff_event'),
    'admin',
    TRUE
)
ON CONFLICT ((LOWER(username)))
DO UPDATE SET
    role = 'admin',
    is_active = TRUE;
