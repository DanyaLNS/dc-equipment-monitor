-- 000003: CSRF token por sesión (aleatorio, expira con la sesión)
ALTER TABLE session ADD COLUMN IF NOT EXISTS csrf_token TEXT;