-- 1) Diagnostico: revisa funcion real cargada en DB
SELECT pg_get_functiondef('fn_login(text,text)'::regprocedure);

-- 2) Diagnostico: verifica si la password actual coincide con la clave esperada
SELECT
  email,
  password = crypt('Admin123!', password) AS matches_admin123,
  CASE WHEN password LIKE '$2%' THEN 'bcrypt' ELSE 'plain_or_unknown' END AS password_state
FROM user_credentials
WHERE lower(trim(email)) = lower(trim('admin@erp.com'));

-- 3) Fix: recrea fn_login tolerante a legacy y con email normalizado
CREATE OR REPLACE FUNCTION fn_login(p_email TEXT, p_password TEXT)
RETURNS TABLE (
    id UUID,
    name TEXT,
    email TEXT,
    role TEXT,
    department TEXT,
    status TEXT,
    permission_ids UUID[],
    permission_codes TEXT[]
)
LANGUAGE sql
AS $$
    SELECT
        u.id,
        u.name,
        uc.email,
        u.role,
        u.department,
        u.status,
        u.permission_ids,
        ARRAY(
            SELECT p.code
            FROM permissions p
            WHERE p.id = ANY(u.permission_ids)
            ORDER BY p.id
        )
    FROM user_credentials uc
    JOIN users u ON u.id = uc.user_id
    WHERE lower(trim(uc.email)) = lower(trim(p_email))
      AND (
        uc.password = crypt(p_password, uc.password)
        OR uc.password = p_password
      );
$$;

-- 4) Migra passwords en texto plano a bcrypt (no rehashea bcrypt)
UPDATE user_credentials
SET password = crypt(password, gen_salt('bf'))
WHERE password IS NOT NULL
  AND password <> ''
  AND password NOT LIKE '$2%';

-- 5) Opcional: reset puntual si un usuario quedo con hash invalido para su clave conocida
-- UPDATE user_credentials
-- SET password = crypt('Admin123!', gen_salt('bf'))
-- WHERE lower(trim(email)) = lower(trim('admin@erp.com'));
