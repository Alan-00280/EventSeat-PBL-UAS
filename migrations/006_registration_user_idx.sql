DROP INDEX uq_user_session_active;

-- PARTIAL UNIQUE INDEX (Kunci pencegah duplikasi sekaligus izin daftar ulang pasca-batal)
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_session_active 
    ON registrations (user_id, session_id) 
    WHERE status IN ('active', 'checked_in');