-- 000003: CSRF token por sesión (aleatorio, expira con la sesión)
ALTER TABLE session DROP COLUMN IF EXISTS csrf_token;