CREATE OR REPLACE FUNCTION fn_create_group_v2(
    p_nombre TEXT,
    p_nivel TEXT,
    p_autor TEXT,
    p_descripcion TEXT
)
RETURNS UUID
LANGUAGE plpgsql
AS $$
DECLARE
    v_group_id UUID;
BEGIN
    INSERT INTO groups (nombre, nivel, autor, integrantes, tickets, descripcion)
    VALUES (p_nombre, p_nivel, p_autor, 0, 0, p_descripcion)
    RETURNING id INTO v_group_id;

    RETURN v_group_id;
END;
$$;

CREATE OR REPLACE FUNCTION fn_create_group(
    p_nombre TEXT,
    p_nivel TEXT,
    p_autor TEXT,
    p_integrantes INTEGER,
    p_tickets INTEGER,
    p_descripcion TEXT
)
RETURNS UUID
LANGUAGE plpgsql
AS $$
BEGIN
    RETURN fn_create_group_v2(p_nombre, p_nivel, p_autor, p_descripcion);
END;
$$;

CREATE OR REPLACE FUNCTION fn_update_group(
    p_group_id UUID,
    p_nombre TEXT,
    p_nivel TEXT,
    p_autor TEXT,
    p_descripcion TEXT
)
RETURNS SETOF groups
LANGUAGE plpgsql
AS $$
DECLARE
    v_nombre TEXT;
    v_nivel TEXT;
    v_autor TEXT;
    v_descripcion TEXT;
    v_has_updated_at BOOLEAN;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM groups WHERE id = p_group_id) THEN
        RETURN;
    END IF;

    v_nombre := NULLIF(BTRIM(p_nombre), '');
    v_nivel := NULLIF(BTRIM(p_nivel), '');
    v_autor := NULLIF(BTRIM(p_autor), '');
    v_descripcion := NULLIF(BTRIM(p_descripcion), '');

    IF v_nombre IS NOT NULL AND EXISTS (
        SELECT 1
        FROM groups g
        WHERE LOWER(BTRIM(g.nombre)) = LOWER(v_nombre)
          AND g.id <> p_group_id
    ) THEN
        RAISE EXCEPTION 'group_name_exists';
    END IF;

    SELECT EXISTS (
        SELECT 1
        FROM information_schema.columns c
        WHERE c.table_schema = CURRENT_SCHEMA()
          AND c.table_name = 'groups'
          AND c.column_name = 'updated_at'
    ) INTO v_has_updated_at;

    IF v_has_updated_at THEN
        UPDATE groups
        SET
            nombre = COALESCE(v_nombre, nombre),
            nivel = COALESCE(v_nivel, nivel),
            autor = COALESCE(v_autor, autor),
            descripcion = COALESCE(v_descripcion, descripcion),
            updated_at = NOW()
        WHERE id = p_group_id;
    ELSE
        UPDATE groups
        SET
            nombre = COALESCE(v_nombre, nombre),
            nivel = COALESCE(v_nivel, nivel),
            autor = COALESCE(v_autor, autor),
            descripcion = COALESCE(v_descripcion, descripcion)
        WHERE id = p_group_id;
    END IF;

    RETURN QUERY
    SELECT *
    FROM groups g
    WHERE g.id = p_group_id;
END;
$$;

CREATE OR REPLACE FUNCTION fn_delete_group(
    p_group_id UUID
)
RETURNS BOOLEAN
LANGUAGE plpgsql
AS $$
DECLARE
    v_deleted_rows INTEGER;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM groups WHERE id = p_group_id) THEN
        RETURN FALSE;
    END IF;

    IF to_regprocedure('fn_delete_tickets_by_group_id(uuid)') IS NOT NULL THEN
        EXECUTE 'SELECT fn_delete_tickets_by_group_id($1)' USING p_group_id;
    ELSIF to_regclass('tickets') IS NOT NULL THEN
        IF to_regclass('ticket_comments') IS NOT NULL THEN
            DELETE FROM ticket_comments
            WHERE ticket_id IN (
                SELECT t.id
                FROM tickets t
                WHERE t.group_id = p_group_id
            );
        END IF;

        IF to_regclass('ticket_history') IS NOT NULL THEN
            DELETE FROM ticket_history
            WHERE ticket_id IN (
                SELECT t.id
                FROM tickets t
                WHERE t.group_id = p_group_id
            );
        END IF;

        DELETE FROM tickets
        WHERE group_id = p_group_id;
    END IF;

    DELETE FROM group_members
    WHERE group_id = p_group_id;

    DELETE FROM groups
    WHERE id = p_group_id;

    GET DIAGNOSTICS v_deleted_rows = ROW_COUNT;
    RETURN v_deleted_rows > 0;
END;
$$;

CREATE OR REPLACE FUNCTION fn_add_group_member_by_ids(
    p_group_id UUID,
    p_user_id UUID
)
RETURNS BOOLEAN
LANGUAGE plpgsql
AS $$
DECLARE
    v_affected_rows INTEGER;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM groups WHERE id = p_group_id) THEN
        RAISE EXCEPTION 'group_not_found';
    END IF;

    IF NOT EXISTS (SELECT 1 FROM users WHERE id = p_user_id) THEN
        RAISE EXCEPTION 'user_not_found';
    END IF;

    INSERT INTO group_members (group_id, user_id)
    VALUES (p_group_id, p_user_id)
    ON CONFLICT (group_id, user_id) DO NOTHING;

    GET DIAGNOSTICS v_affected_rows = ROW_COUNT;
    RETURN v_affected_rows > 0;
END;
$$;

CREATE OR REPLACE FUNCTION fn_add_group_member(
    p_group_nombre TEXT,
    p_user_name TEXT
)
RETURNS BOOLEAN
LANGUAGE plpgsql
AS $$
DECLARE
    v_group_id UUID;
    v_user_id UUID;
BEGIN
    SELECT g.id
    INTO v_group_id
    FROM groups g
    WHERE g.nombre = p_group_nombre
    ORDER BY g.id
    LIMIT 1;

    IF v_group_id IS NULL THEN
        RAISE EXCEPTION 'group_not_found';
    END IF;

    SELECT u.id
    INTO v_user_id
    FROM users u
    WHERE u.name = p_user_name
    ORDER BY u.id
    LIMIT 1;

    IF v_user_id IS NULL THEN
        RAISE EXCEPTION 'user_not_found';
    END IF;

    RETURN fn_add_group_member_by_ids(v_group_id, v_user_id);
END;
$$;

CREATE OR REPLACE FUNCTION fn_get_group_with_members_by_id(p_group_id UUID)
RETURNS TABLE (
    id UUID,
    nombre TEXT,
    nivel TEXT,
    autor TEXT,
    integrantes INTEGER,
    tickets INTEGER,
    descripcion TEXT,
    miembros JSONB
)
LANGUAGE sql
AS $$
    SELECT
        g.id,
        g.nombre,
        g.nivel,
        g.autor,
        g.integrantes,
        g.tickets,
        g.descripcion,
        COALESCE(
            jsonb_agg(
                jsonb_build_object(
                    'user_id', gm.user_id,
                    'name', u.name,
                    'email', uc.email
                )
            ) FILTER (WHERE gm.user_id IS NOT NULL),
            '[]'::jsonb
        ) AS miembros
    FROM groups g
    LEFT JOIN group_members gm ON gm.group_id = g.id
    LEFT JOIN users u ON u.id = gm.user_id
    LEFT JOIN user_credentials uc ON uc.user_id = u.id
    WHERE g.id = p_group_id
    GROUP BY g.id
    ORDER BY g.id;
$$;

CREATE OR REPLACE FUNCTION fn_get_groups_with_members()
RETURNS TABLE (
    id UUID,
    nombre TEXT,
    nivel TEXT,
    autor TEXT,
    integrantes INTEGER,
    tickets INTEGER,
    descripcion TEXT,
    miembros JSONB
)
LANGUAGE sql
AS $$
    SELECT
        g.id,
        g.nombre,
        g.nivel,
        g.autor,
        g.integrantes,
        g.tickets,
        g.descripcion,
        COALESCE(
            jsonb_agg(
                jsonb_build_object(
                    'user_id', gm.user_id,
                    'name', u.name,
                    'email', uc.email
                )
            ) FILTER (WHERE gm.user_id IS NOT NULL),
            '[]'::jsonb
        ) AS miembros
    FROM groups g
    LEFT JOIN group_members gm ON gm.group_id = g.id
    LEFT JOIN users u ON u.id = gm.user_id
    LEFT JOIN user_credentials uc ON uc.user_id = u.id
    GROUP BY g.id
    ORDER BY g.id;
$$;

CREATE OR REPLACE FUNCTION fn_get_groups_with_members_by_user_id(p_user_id UUID)
RETURNS TABLE (
    id UUID,
    nombre TEXT,
    nivel TEXT,
    autor TEXT,
    integrantes INTEGER,
    tickets INTEGER,
    descripcion TEXT,
    miembros JSONB
)
LANGUAGE sql
AS $$
    SELECT
        g.id,
        g.nombre,
        g.nivel,
        g.autor,
        g.integrantes,
        g.tickets,
        g.descripcion,
        COALESCE(
            jsonb_agg(
                jsonb_build_object(
                    'user_id', gm.user_id,
                    'name', u.name
                )
            ) FILTER (WHERE gm.user_id IS NOT NULL),
            '[]'::jsonb
        ) AS miembros
    FROM groups g
    LEFT JOIN group_members gm ON gm.group_id = g.id
    LEFT JOIN users u ON u.id = gm.user_id
    WHERE EXISTS (
        SELECT 1
        FROM group_members gm_filter
        WHERE gm_filter.group_id = g.id
          AND gm_filter.user_id = p_user_id
    )
    GROUP BY g.id
    ORDER BY g.id;
$$;
