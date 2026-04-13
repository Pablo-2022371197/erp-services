CREATE OR REPLACE FUNCTION fn_create_ticket(
    p_group_nombre TEXT,
    p_titulo TEXT,
    p_descripcion TEXT,
    p_estado TEXT,
    p_asignado_a TEXT,
    p_prioridad TEXT,
    p_fecha_limite TIMESTAMPTZ
)
RETURNS UUID
LANGUAGE plpgsql
AS $$
DECLARE
    v_ticket_id UUID;
BEGIN
    INSERT INTO tickets (
        group_id,
        titulo,
        descripcion,
        estado,
        asignado_a,
        prioridad,
        fecha_creacion,
        fecha_limite
    )
    VALUES (
        (SELECT id FROM groups WHERE nombre = p_group_nombre),
        p_titulo,
        p_descripcion,
        p_estado,
        p_asignado_a,
        p_prioridad,
        NOW(),
        p_fecha_limite
    )
    RETURNING id INTO v_ticket_id;

    RETURN v_ticket_id;
END;
$$;

CREATE OR REPLACE FUNCTION fn_get_ticket_by_id(p_ticket_id UUID)
RETURNS TABLE (
    id UUID,
    group_id UUID,
    titulo TEXT,
    descripcion TEXT,
    estado TEXT,
    asignado_a TEXT,
    prioridad TEXT,
    fecha_creacion TIMESTAMPTZ,
    fecha_limite TIMESTAMPTZ,
    comentarios JSONB,
    historial JSONB,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
)
LANGUAGE sql
AS $$
    SELECT
        t.id,
        t.group_id,
        t.titulo,
        t.descripcion,
        t.estado,
        t.asignado_a,
        t.prioridad,
        t.fecha_creacion,
        t.fecha_limite,
        COALESCE(
            (
                SELECT jsonb_agg(
                    jsonb_build_object(
                        'id', c.id,
                        'autor', c.autor,
                        'texto', c.texto,
                        'fecha', c.fecha
                    )
                    ORDER BY c.fecha
                )
                FROM ticket_comments c
                WHERE c.ticket_id = t.id
            ),
            '[]'::jsonb
        ) AS comentarios,
        COALESCE(
            (
                SELECT jsonb_agg(
                    jsonb_build_object(
                        'id', h.id,
                        'campo', h.campo,
                        'valor_anterior', h.valor_anterior,
                        'valor_nuevo', h.valor_nuevo,
                        'fecha', h.fecha,
                        'autor', h.autor
                    )
                    ORDER BY h.fecha
                )
                FROM ticket_history h
                WHERE h.ticket_id = t.id
            ),
            '[]'::jsonb
        ) AS historial,
        t.created_at,
        t.updated_at
    FROM tickets t
    WHERE t.id = p_ticket_id;
$$;

CREATE OR REPLACE FUNCTION fn_get_all_tickets()
RETURNS TABLE (
    id UUID,
    group_id UUID,
    titulo TEXT,
    descripcion TEXT,
    estado TEXT,
    asignado_a TEXT,
    prioridad TEXT,
    fecha_creacion TIMESTAMPTZ,
    fecha_limite TIMESTAMPTZ,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ,
    comments_count BIGINT,
    history_count BIGINT
)
LANGUAGE sql
AS $$
    SELECT
        t.id,
        t.group_id,
        t.titulo,
        t.descripcion,
        t.estado,
        t.asignado_a,
        t.prioridad,
        t.fecha_creacion,
        t.fecha_limite,
        t.created_at,
        t.updated_at,
        COALESCE(c.comments_count, 0) AS comments_count,
        COALESCE(h.history_count, 0) AS history_count
    FROM tickets t
    LEFT JOIN (
        SELECT ticket_id, COUNT(*) AS comments_count
        FROM ticket_comments
        GROUP BY ticket_id
    ) c ON c.ticket_id = t.id
    LEFT JOIN (
        SELECT ticket_id, COUNT(*) AS history_count
        FROM ticket_history
        GROUP BY ticket_id
    ) h ON h.ticket_id = t.id
    ORDER BY t.id;
$$;

CREATE OR REPLACE FUNCTION fn_get_tickets_by_estado(p_estado TEXT)
RETURNS TABLE (
    id UUID,
    group_id UUID,
    titulo TEXT,
    descripcion TEXT,
    estado TEXT,
    asignado_a TEXT,
    prioridad TEXT,
    fecha_creacion TIMESTAMPTZ,
    fecha_limite TIMESTAMPTZ,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
)
LANGUAGE sql
AS $$
    SELECT
        t.id,
        t.group_id,
        t.titulo,
        t.descripcion,
        t.estado,
        t.asignado_a,
        t.prioridad,
        t.fecha_creacion,
        t.fecha_limite,
        t.created_at,
        t.updated_at
    FROM tickets t
    WHERE t.estado = p_estado
    ORDER BY t.fecha_limite;
$$;

CREATE OR REPLACE FUNCTION fn_update_ticket_status(
    p_ticket_id UUID,
    p_nuevo_estado TEXT,
    p_autor TEXT DEFAULT 'Sistema'
)
RETURNS SETOF tickets
LANGUAGE plpgsql
AS $$
DECLARE
    v_estado_anterior TEXT;
BEGIN
    SELECT estado INTO v_estado_anterior
    FROM tickets
    WHERE id = p_ticket_id;

    UPDATE tickets
    SET estado = p_nuevo_estado
    WHERE id = p_ticket_id;

    IF v_estado_anterior IS DISTINCT FROM p_nuevo_estado THEN
        INSERT INTO ticket_history (ticket_id, campo, valor_anterior, valor_nuevo, fecha, autor)
        VALUES (p_ticket_id, 'Estado', v_estado_anterior, p_nuevo_estado, NOW(), p_autor);
    END IF;

    RETURN QUERY
    SELECT *
    FROM tickets
    WHERE id = p_ticket_id;
END;
$$;

CREATE OR REPLACE FUNCTION fn_add_ticket_comment(
    p_ticket_id UUID,
    p_autor TEXT,
    p_texto TEXT,
    p_fecha TIMESTAMPTZ DEFAULT NOW()
)
RETURNS UUID
LANGUAGE plpgsql
AS $$
DECLARE
    v_comment_id UUID;
BEGIN
    INSERT INTO ticket_comments (ticket_id, autor, texto, fecha)
    VALUES (p_ticket_id, p_autor, p_texto, p_fecha)
    RETURNING id INTO v_comment_id;

    RETURN v_comment_id;
END;
$$;

CREATE OR REPLACE FUNCTION fn_add_ticket_history(
    p_ticket_id UUID,
    p_campo TEXT,
    p_valor_anterior TEXT,
    p_valor_nuevo TEXT,
    p_autor TEXT,
    p_fecha TIMESTAMPTZ DEFAULT NOW()
)
RETURNS UUID
LANGUAGE plpgsql
AS $$
DECLARE
    v_history_id UUID;
BEGIN
    INSERT INTO ticket_history (ticket_id, campo, valor_anterior, valor_nuevo, fecha, autor)
    VALUES (p_ticket_id, p_campo, p_valor_anterior, p_valor_nuevo, p_fecha, p_autor)
    RETURNING id INTO v_history_id;

    RETURN v_history_id;
END;
$$;

CREATE OR REPLACE FUNCTION fn_delete_tickets_by_group_id(
    p_group_id UUID
)
RETURNS TABLE (
    deleted_tickets BIGINT
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_deleted_tickets BIGINT;
BEGIN
    IF to_regclass('tickets') IS NULL THEN
        RETURN QUERY SELECT 0::BIGINT;
        RETURN;
    END IF;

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

    GET DIAGNOSTICS v_deleted_tickets = ROW_COUNT;
    RETURN QUERY SELECT v_deleted_tickets;
END;
$$;
