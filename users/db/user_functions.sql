CREATE EXTENSION IF NOT EXISTS pgcrypto;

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
      AND uc.password = crypt(p_password, uc.password);
$$;

CREATE OR REPLACE FUNCTION fn_register_user(
    p_name TEXT,
    p_email TEXT,
    p_password TEXT,
    p_role TEXT,
    p_department TEXT,
    p_status TEXT,
    p_permission_codes TEXT[]
)
RETURNS UUID
LANGUAGE plpgsql
AS $$
DECLARE
    v_user_id UUID;
BEGIN
    INSERT INTO users (name, role, department, status, permission_ids)
    VALUES (
        p_name,
        p_role,
        p_department,
        p_status,
        (
            SELECT COALESCE(ARRAY_AGG(id ORDER BY code), '{}'::UUID[])
            FROM permissions
            WHERE code = ANY(p_permission_codes)
        )
    )
    RETURNING id INTO v_user_id;

    INSERT INTO user_credentials (user_id, email, password)
    VALUES (v_user_id, lower(trim(p_email)), crypt(p_password, gen_salt('bf')));

    RETURN v_user_id;
END;
$$;

CREATE OR REPLACE FUNCTION fn_create_user(
    p_name TEXT,
    p_email TEXT,
    p_password TEXT,
    p_role TEXT,
    p_department TEXT,
    p_phone TEXT,
    p_join_date DATE,
    p_status TEXT,
    p_address TEXT,
    p_city TEXT,
    p_country TEXT,
    p_bio TEXT,
    p_linkedin TEXT,
    p_github TEXT,
    p_permission_codes TEXT[]
)
RETURNS UUID
LANGUAGE plpgsql
AS $$
DECLARE
    v_user_id UUID;
BEGIN
    INSERT INTO users (
        name, role, department, phone, join_date, status,
        address, city, country, bio, linkedin, github, permission_ids
    )
    VALUES (
        p_name, p_role, p_department, p_phone, p_join_date, p_status,
        p_address, p_city, p_country, p_bio, p_linkedin, p_github,
        (
            SELECT COALESCE(ARRAY_AGG(id ORDER BY code), '{}'::UUID[])
            FROM permissions
            WHERE code = ANY(p_permission_codes)
        )
    )
    RETURNING id INTO v_user_id;

    INSERT INTO user_credentials (user_id, email, password)
    VALUES (v_user_id, lower(trim(p_email)), crypt(p_password, gen_salt('bf')));

    RETURN v_user_id;
END;
$$;

CREATE OR REPLACE FUNCTION fn_get_user_by_id(p_user_id UUID)
RETURNS TABLE (
    id UUID,
    name TEXT,
    role TEXT,
    department TEXT,
    phone TEXT,
    join_date DATE,
    status TEXT,
    address TEXT,
    city TEXT,
    country TEXT,
    bio TEXT,
    linkedin TEXT,
    github TEXT,
    permission_ids UUID[],
    email TEXT
)
LANGUAGE sql
AS $$
    SELECT
        u.id,
        u.name,
        u.role,
        u.department,
        u.phone,
        u.join_date,
        u.status,
        u.address,
        u.city,
        u.country,
        u.bio,
        u.linkedin,
        u.github,
        u.permission_ids,
        uc.email
    FROM users u
    LEFT JOIN user_credentials uc ON uc.user_id = u.id
    WHERE u.id = p_user_id;
$$;

CREATE OR REPLACE FUNCTION fn_get_all_users()
RETURNS TABLE (
    id UUID,
    name TEXT,
    role TEXT,
    department TEXT,
    status TEXT,
    email TEXT
)
LANGUAGE sql
AS $$
    SELECT
        u.id,
        u.name,
        u.role,
        u.department,
        u.status,
        uc.email
    FROM users u
    LEFT JOIN user_credentials uc ON uc.user_id = u.id
    ORDER BY u.id;
$$;

CREATE OR REPLACE FUNCTION fn_get_permissions()
RETURNS TABLE (
    id UUID,
    code TEXT,
    description TEXT
)
LANGUAGE sql
AS $$
    SELECT id, code, description
    FROM permissions
    ORDER BY id;
$$;

CREATE OR REPLACE FUNCTION fn_update_user_permissions_by_email(
    p_email TEXT,
    p_permission_codes TEXT[]
)
RETURNS TABLE (
    id UUID,
    name TEXT,
    permission_ids UUID[]
)
LANGUAGE sql
AS $$
    UPDATE users u
    SET permission_ids = (
        SELECT COALESCE(ARRAY_AGG(id ORDER BY code), '{}'::UUID[])
        FROM permissions
        WHERE code = ANY(p_permission_codes)
    )
    WHERE u.id = (SELECT user_id FROM user_credentials WHERE email = p_email)
    RETURNING u.id, u.name, u.permission_ids;
$$;

CREATE OR REPLACE FUNCTION fn_get_user_permissions_by_email(p_email TEXT)
RETURNS TABLE (
    id UUID,
    name TEXT,
    email TEXT,
    permission_ids UUID[],
    permission_codes TEXT[]
)
LANGUAGE sql
AS $$
    SELECT
        u.id,
        u.name,
        uc.email,
        u.permission_ids,
        ARRAY(
            SELECT p.code
            FROM permissions p
            WHERE p.id = ANY(u.permission_ids)
            ORDER BY p.id
        ) AS permission_codes
    FROM users u
    JOIN user_credentials uc ON uc.user_id = u.id
    WHERE uc.email = p_email;
$$;

CREATE TABLE IF NOT EXISTS password_reset_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_password_reset_tokens_user_id
    ON password_reset_tokens(user_id);

CREATE INDEX IF NOT EXISTS idx_password_reset_tokens_expires_at
    ON password_reset_tokens(expires_at);

CREATE OR REPLACE FUNCTION fn_forgot_password(
    p_email TEXT,
    p_reset_url_base TEXT,
    p_expires_minutes INTEGER DEFAULT 15
)
RETURNS TABLE (
    email TEXT,
    user_id UUID,
    reset_token TEXT,
    reset_url TEXT,
    expires_at TIMESTAMPTZ
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_email TEXT := lower(trim(COALESCE(p_email, '')));
    v_reset_url_base TEXT := trim(COALESCE(p_reset_url_base, ''));
    v_user_id UUID;
    v_reset_token TEXT;
    v_expires_at TIMESTAMPTZ;
    v_separator TEXT;
BEGIN
    IF v_email = '' THEN
        RETURN QUERY
        SELECT v_email, NULL::UUID, NULL::TEXT, NULL::TEXT, NULL::TIMESTAMPTZ;
        RETURN;
    END IF;

    SELECT uc.user_id
    INTO v_user_id
    FROM user_credentials uc
    WHERE lower(trim(uc.email)) = v_email
    LIMIT 1;

    IF v_user_id IS NULL THEN
        RETURN QUERY
        SELECT v_email, NULL::UUID, NULL::TEXT, NULL::TEXT, NULL::TIMESTAMPTZ;
        RETURN;
    END IF;

        UPDATE password_reset_tokens prt
        SET used_at = NOW()
        WHERE prt.user_id = v_user_id
            AND prt.used_at IS NULL
            AND prt.expires_at > NOW();

    v_reset_token := encode(gen_random_bytes(32), 'hex');
    v_expires_at := NOW() + make_interval(mins => GREATEST(COALESCE(p_expires_minutes, 15), 1));

    INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
    VALUES (v_user_id, crypt(v_reset_token, gen_salt('bf')), v_expires_at);

    IF v_reset_url_base = '' THEN
        RETURN QUERY
        SELECT v_email, v_user_id, v_reset_token, NULL::TEXT, v_expires_at;
        RETURN;
    END IF;

    IF strpos(v_reset_url_base, '?') > 0 THEN
        v_separator := '&';
    ELSE
        v_separator := '?';
    END IF;

    RETURN QUERY
    SELECT
        v_email,
        v_user_id,
        v_reset_token,
        v_reset_url_base || v_separator || 'token=' || v_reset_token || '&email=' || v_email,
        v_expires_at;
END;
$$;

CREATE OR REPLACE FUNCTION fn_reset_password(
    p_token TEXT,
    p_new_password TEXT,
    p_confirm_password TEXT,
    p_email TEXT DEFAULT NULL
)
RETURNS TABLE (
    success BOOLEAN,
    message TEXT,
    user_id UUID
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_token TEXT := trim(COALESCE(p_token, ''));
    v_new_password TEXT := COALESCE(p_new_password, '');
    v_confirm_password TEXT := COALESCE(p_confirm_password, '');
    v_email TEXT := lower(trim(COALESCE(p_email, '')));
    v_token_id UUID;
    v_user_id UUID;
    v_current_password_hash TEXT;
BEGIN
    IF v_token = '' THEN
        RETURN QUERY SELECT FALSE, 'token es obligatorio', NULL::UUID;
        RETURN;
    END IF;

    IF v_new_password = '' OR v_confirm_password = '' THEN
        RETURN QUERY SELECT FALSE, 'newPassword y confirmPassword son obligatorios', NULL::UUID;
        RETURN;
    END IF;

    IF v_new_password <> v_confirm_password THEN
        RETURN QUERY SELECT FALSE, 'confirmPassword debe coincidir con newPassword', NULL::UUID;
        RETURN;
    END IF;

    IF length(v_new_password) < 10
       OR v_new_password !~ '[A-Z]'
       OR v_new_password !~ '[a-z]'
       OR v_new_password !~ '[0-9]'
       OR v_new_password !~ '[@#$%&*!]' THEN
        RETURN QUERY SELECT FALSE, 'password no cumple la politica de seguridad', NULL::UUID;
        RETURN;
    END IF;

    SELECT prt.id, prt.user_id
    INTO v_token_id, v_user_id
    FROM password_reset_tokens prt
    JOIN user_credentials uc ON uc.user_id = prt.user_id
    WHERE prt.used_at IS NULL
      AND prt.expires_at > NOW()
      AND prt.token_hash = crypt(v_token, prt.token_hash)
      AND (v_email = '' OR lower(trim(uc.email)) = v_email)
    ORDER BY prt.created_at DESC
    LIMIT 1;

    IF v_token_id IS NULL OR v_user_id IS NULL THEN
        RETURN QUERY SELECT FALSE, 'token invalido o expirado', NULL::UUID;
        RETURN;
    END IF;

    SELECT uc.password
    INTO v_current_password_hash
    FROM user_credentials uc
    WHERE uc.user_id = v_user_id
    LIMIT 1;

    IF v_current_password_hash IS NULL THEN
        RETURN QUERY SELECT FALSE, 'credenciales no disponibles para el usuario', NULL::UUID;
        RETURN;
    END IF;

    IF v_current_password_hash = crypt(v_new_password, v_current_password_hash) THEN
        RETURN QUERY SELECT FALSE, 'la nueva contrasena no puede ser igual a la actual', NULL::UUID;
        RETURN;
    END IF;

    UPDATE user_credentials uc
    SET password = crypt(v_new_password, gen_salt('bf'))
    WHERE uc.user_id = v_user_id;

    UPDATE password_reset_tokens
    SET used_at = NOW()
    WHERE id = v_token_id;

        UPDATE password_reset_tokens prt
        SET used_at = NOW()
        WHERE prt.user_id = v_user_id
            AND prt.used_at IS NULL;

    RETURN QUERY SELECT TRUE, 'Contrasena actualizada correctamente', v_user_id;
END;
$$;