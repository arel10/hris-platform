-- Fase 3 Hardening:
-- 1. Selaraskan RBAC FINANCE pada leave.calendar = NONE sesuai UU PDP & RBAC-SECURITY.md (tidak melihat jadwal cuti sakit perusahaan).
-- 2. Tambahkan kolom reminder_sent_at pada approval_steps untuk email pengingat 24 jam sebelum eskalasi SLA 48 jam kerja (SRS).

DELETE FROM role_permissions rp
USING roles r, permissions p
WHERE rp.role_id = r.id
  AND rp.permission_id = p.id
  AND r.code = 'FINANCE'
  AND p.code = 'leave.calendar';

UPDATE roles SET updated_at = NOW() WHERE code = 'FINANCE';

ALTER TABLE approval_steps
    ADD COLUMN IF NOT EXISTS reminder_sent_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_approval_steps_reminder
    ON approval_steps (sla_due_at)
    WHERE decision = 'PENDING' AND reminder_sent_at IS NULL AND sla_due_at IS NOT NULL;
