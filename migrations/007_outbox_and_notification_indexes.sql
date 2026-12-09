-- Indeks tambahan untuk menyelaraskan pola Modul 11 (Background Job & Outbox):
-- 1. Riwayat notifikasi user diurutkan berdasarkan outbox_id DESC (bukan id/sent_at)
--    karena urutan eksekusi worker concurrent & retry tidak menjamin urutan kronologis.
CREATE INDEX IF NOT EXISTS idx_notifications_user_outbox
    ON notifications (user_id, outbox_id DESC);

-- 2. Polling outbox oleh relay mengurutkan berdasarkan id ASC dengan FOR UPDATE SKIP LOCKED.
CREATE INDEX IF NOT EXISTS idx_outbox_pending_id
    ON outbox (id ASC)
    WHERE status = 'pending';
