-- Migra contraseñas legacy en texto plano a bcrypt.
-- Es idempotente: no rehashea registros que ya tienen hash bcrypt válido.

UPDATE user_credentials
SET password = crypt(password, gen_salt('bf'))
WHERE password IS NOT NULL
  AND password <> ''
  AND password NOT LIKE '$2%';
