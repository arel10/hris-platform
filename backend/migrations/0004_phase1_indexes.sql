-- Indeks parsial tambahan untuk agregasi headcount per jabatan dan lokasi kantor (Fase 1).
CREATE INDEX IF NOT EXISTS idx_emp_employments_position ON employee_employments (position_id) WHERE is_current;
CREATE INDEX IF NOT EXISTS idx_emp_employments_office ON employee_employments (office_location_id) WHERE is_current;
