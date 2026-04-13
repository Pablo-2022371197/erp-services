const { requirePermission, isGlobalTicketsAdmin } = require("../middleware/auth");
const { isUUID, sendError, sendResponse } = require("../httpx");

function normalizeDate(value) {
    if (value === undefined || value === null || String(value).trim() === "") {
        return null;
    }

    const date = new Date(String(value));
    if (Number.isNaN(date.getTime())) {
        return null;
    }

    return date.toISOString();
}

function parseOptionalStringField(body, ...keys) {
    for (const key of keys) {
        if (Object.prototype.hasOwnProperty.call(body, key)) {
            const rawValue = body[key];
            if (rawValue === null) {
                return { present: true, value: null };
            }

            const normalized = String(rawValue).trim();
            return { present: true, value: normalized === "" ? null : normalized };
        }
    }

    return { present: false, value: null };
}

function parseOptionalDateField(body, ...keys) {
    for (const key of keys) {
        if (Object.prototype.hasOwnProperty.call(body, key)) {
            const rawValue = body[key];
            if (rawValue === null || String(rawValue).trim() === "") {
                return { present: true, value: null, valid: true };
            }

            const normalized = normalizeDate(rawValue);
            if (!normalized) {
                return { present: true, value: null, valid: false };
            }

            return { present: true, value: normalized, valid: true };
        }
    }

    return { present: false, value: null, valid: true };
}

function toHistoryValue(value) {
    if (value === null || value === undefined) {
        return "";
    }

    return String(value);
}

function getAuthorFromClaims(claims) {
    if (!claims || typeof claims !== "object") {
        return "Sistema";
    }

    if (String(claims.email || "").trim() !== "") {
        return String(claims.email).trim();
    }

    if (String(claims.userId || "").trim() !== "") {
        return String(claims.userId).trim();
    }

    return "Sistema";
}

function mapTicketRow(row) {
    return {
        ...row,
        id: row.id ? String(row.id) : row.id,
        group_id: row.group_id ? String(row.group_id) : row.group_id,
        comentarios: row.comentarios ?? [],
        historial: row.historial ?? [],
    };
}

function getScopedUserId(claims) {
    return String(claims?.userId || claims?.sub || "").trim();
}

function resolveAccessScope(claims) {
    const isAdmin = isGlobalTicketsAdmin(claims);
    const userId = getScopedUserId(claims);
    const valid = isAdmin || isUUID(userId);

    return { isAdmin, userId, valid };
}

async function canAccessGroup(pool, userId, groupId) {
    const { rows } = await pool.query(
        `
        SELECT EXISTS (
            SELECT 1
            FROM group_members gm
            WHERE gm.group_id = $1::uuid
              AND gm.user_id = $2::uuid
        ) AS allowed
    `,
        [groupId, userId]
    );

    return Boolean(rows[0]?.allowed);
}

async function canAccessTicket(pool, userId, ticketId) {
    const { rows } = await pool.query(
        `
        SELECT EXISTS (
                   SELECT 1
                   FROM tickets t
                   JOIN group_members gm ON gm.group_id = t.group_id
                   WHERE t.id = $1::uuid
                     AND gm.user_id = $2::uuid
               ) AS allowed
    `,
        [ticketId, userId]
    );

    return Boolean(rows[0]?.allowed);
}

async function resolveGroupIdByName(pool, groupNombre) {
    const { rows } = await pool.query(
        `
        SELECT g.id::text AS id
        FROM groups g
        WHERE lower(trim(g.nombre)) = lower(trim($1))
        LIMIT 1
    `,
        [groupNombre]
    );

    return rows[0]?.id || "";
}

module.exports = async function registerTicketRoutes(app, options) {
    const { pool, jwtSecret } = options;

    app.get(
        "/api/v1/tickets",
        { preHandler: requirePermission(jwtSecret, ["ticket_view"]) },
        async (request, reply) => {
            try {
                const scope = resolveAccessScope(request.userClaims);
                if (!scope.valid) {
                    return sendError(reply, 401, 5002, "token invalido o expirado");
                }

                let rows;
                if (scope.isAdmin) {
                    ({ rows } = await pool.query(`
                    SELECT
                        id::text,
                        group_id::text,
                        titulo,
                        descripcion,
                        estado,
                        asignado_a,
                        prioridad,
                        fecha_creacion,
                        fecha_limite,
                        created_at,
                        updated_at,
                        comments_count,
                        history_count
                    FROM fn_get_all_tickets()
                `));
                } else {
                    ({ rows } = await pool.query(
                        `
                        SELECT
                            t.id::text,
                            t.group_id::text,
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
                        WHERE EXISTS (
                            SELECT 1
                            FROM group_members gm
                            WHERE gm.group_id = t.group_id
                              AND gm.user_id = $1::uuid
                        )
                        ORDER BY t.id
                    `,
                        [scope.userId]
                    ));
                }

                return sendResponse(reply, 200, 0, rows);
            } catch (error) {
                request.log.error(error, "error al obtener tickets");
                return sendError(reply, 500, 7001, "no se pudieron obtener los tickets");
            }
        }
    );

    app.get(
        "/api/v1/tickets/estado/:estado",
        { preHandler: requirePermission(jwtSecret, ["ticket_view"]) },
        async (request, reply) => {
            const estado = String(request.params?.estado || "").trim();
            if (!estado) {
                return sendError(reply, 400, 7002, "estado es obligatorio");
            }

            try {
                const scope = resolveAccessScope(request.userClaims);
                if (!scope.valid) {
                    return sendError(reply, 401, 5002, "token invalido o expirado");
                }

                let rows;
                if (scope.isAdmin) {
                    ({ rows } = await pool.query(
                        `
                        SELECT
                            id::text,
                            group_id::text,
                            titulo,
                            descripcion,
                            estado,
                            asignado_a,
                            prioridad,
                            fecha_creacion,
                            fecha_limite,
                            created_at,
                            updated_at
                        FROM fn_get_tickets_by_estado($1)
                    `,
                        [estado]
                    ));
                } else {
                    ({ rows } = await pool.query(
                        `
                        SELECT
                            t.id::text,
                            t.group_id::text,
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
                        WHERE t.estado = $1
                          AND EXISTS (
                              SELECT 1
                              FROM group_members gm
                              WHERE gm.group_id = t.group_id
                                AND gm.user_id = $2::uuid
                          )
                        ORDER BY t.fecha_limite
                    `,
                        [estado, scope.userId]
                    ));
                }

                return sendResponse(reply, 200, 0, rows);
            } catch (error) {
                request.log.error(error, "error al obtener tickets por estado");
                return sendError(reply, 500, 7003, "no se pudieron obtener los tickets por estado");
            }
        }
    );

    app.get(
        "/api/v1/tickets/group/:groupId",
        { preHandler: requirePermission(jwtSecret, ["ticket_view"]) },
        async (request, reply) => {
            const groupId = String(request.params?.groupId || "").trim();
            if (!isUUID(groupId)) {
                return sendError(reply, 400, 7601, "group_id invalido");
            }

            try {
                const scope = resolveAccessScope(request.userClaims);
                if (!scope.valid) {
                    return sendError(reply, 401, 5002, "token invalido o expirado");
                }

                if (!scope.isAdmin) {
                    const allowed = await canAccessGroup(pool, scope.userId, groupId);
                    if (!allowed) {
                        return sendError(reply, 403, 5003, "permisos insuficientes");
                    }
                }

                const { rows } = await pool.query(
                    `
                    SELECT
                        t.id::text,
                        t.group_id::text,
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
                    WHERE t.group_id = $1::uuid
                    ORDER BY t.created_at DESC
                `,
                    [groupId]
                );

                return sendResponse(reply, 200, 0, rows);
            } catch (error) {
                request.log.error(error, "error al obtener tickets por group_id");
                return sendError(reply, 500, 7602, "no se pudieron obtener los tickets del grupo");
            }
        }
    );

    app.get(
        "/api/v1/tickets/:ticketId",
        { preHandler: requirePermission(jwtSecret, ["ticket_view"]) },
        async (request, reply) => {
            const ticketId = String(request.params?.ticketId || "").trim();
            if (!isUUID(ticketId)) {
                return sendError(reply, 400, 7004, "ticket_id invalido");
            }

            try {
                const scope = resolveAccessScope(request.userClaims);
                if (!scope.valid) {
                    return sendError(reply, 401, 5002, "token invalido o expirado");
                }

                if (!scope.isAdmin) {
                    const allowed = await canAccessTicket(pool, scope.userId, ticketId);
                    if (!allowed) {
                        return sendError(reply, 404, 7005, "ticket no encontrado");
                    }
                }

                const { rows } = await pool.query(
                    `
                    SELECT
                        id::text,
                        group_id::text,
                        titulo,
                        descripcion,
                        estado,
                        asignado_a,
                        prioridad,
                        fecha_creacion,
                        fecha_limite,
                        comentarios,
                        historial,
                        created_at,
                        updated_at
                    FROM fn_get_ticket_by_id($1)
                    LIMIT 1
                `,
                    [ticketId]
                );

                if (rows.length === 0) {
                    return sendError(reply, 404, 7005, "ticket no encontrado");
                }

                return sendResponse(reply, 200, 0, [mapTicketRow(rows[0])]);
            } catch (error) {
                request.log.error(error, "error al obtener ticket por id");
                return sendError(reply, 500, 7006, "no se pudo obtener el ticket");
            }
        }
    );

    app.post(
        "/api/v1/tickets/create",
        { preHandler: requirePermission(jwtSecret, ["ticket_add"]) },
        async (request, reply) => {
            const body = request.body || {};

            const groupNombre = String(body.group_nombre || body.groupNombre || "").trim();
            const titulo = String(body.titulo || "").trim();
            const descripcion = String(body.descripcion || "").trim();
            const estado = String(body.estado || "").trim();
            const asignadoA = String(body.asignado_a || body.asignadoA || "").trim();
            const prioridad = String(body.prioridad || "").trim();
            const fechaLimite = normalizeDate(body.fecha_limite || body.fechaLimite);

            if (!groupNombre || !titulo || !estado || !prioridad) {
                return sendError(reply, 400, 7101, "group_nombre, titulo, estado y prioridad son obligatorios");
            }

            if ((body.fecha_limite || body.fechaLimite) && !fechaLimite) {
                return sendError(reply, 400, 7102, "fecha_limite invalida");
            }

            try {
                const scope = resolveAccessScope(request.userClaims);
                if (!scope.valid) {
                    return sendError(reply, 401, 5002, "token invalido o expirado");
                }

                const groupId = await resolveGroupIdByName(pool, groupNombre);
                if (!isUUID(groupId)) {
                    return sendError(reply, 400, 7104, "group_nombre no encontrado");
                }

                if (!scope.isAdmin) {
                    const allowed = await canAccessGroup(pool, scope.userId, groupId);
                    if (!allowed) {
                        return sendError(reply, 403, 5003, "permisos insuficientes");
                    }
                }

                const result = await pool.query(
                    `SELECT fn_create_ticket($1, $2, $3, $4, $5, $6, $7)::text AS id`,
                    [groupNombre, titulo, descripcion, estado, asignadoA, prioridad, fechaLimite]
                );

                return sendResponse(reply, 201, 0, [
                    {
                        message: "Ticket creado",
                        id: result.rows[0]?.id || null,
                    },
                ]);
            } catch (error) {
                request.log.error(error, "error al crear ticket");
                return sendError(reply, 500, 7103, "no se pudo crear el ticket");
            }
        }
    );

    app.patch(
        "/api/v1/tickets/:ticketId/status",
        { preHandler: requirePermission(jwtSecret, ["ticket_edit_state"]) },
        async (request, reply) => {
            const ticketId = String(request.params?.ticketId || "").trim();
            if (!isUUID(ticketId)) {
                return sendError(reply, 400, 7201, "ticket_id invalido");
            }

            const body = request.body || {};
            const nuevoEstado = String(body.nuevo_estado || body.nuevoEstado || "").trim();
            const autor = String(body.autor || "").trim() || getAuthorFromClaims(request.userClaims);

            if (!nuevoEstado) {
                return sendError(reply, 400, 7202, "nuevo_estado es obligatorio");
            }

            try {
                const scope = resolveAccessScope(request.userClaims);
                if (!scope.valid) {
                    return sendError(reply, 401, 5002, "token invalido o expirado");
                }

                if (!scope.isAdmin) {
                    const allowed = await canAccessTicket(pool, scope.userId, ticketId);
                    if (!allowed) {
                        return sendError(reply, 404, 7203, "ticket no encontrado");
                    }
                }

                const { rows } = await pool.query(
                    `
                    SELECT
                        id::text,
                        group_id::text,
                        titulo,
                        descripcion,
                        estado,
                        asignado_a,
                        prioridad,
                        fecha_creacion,
                        fecha_limite,
                        created_at,
                        updated_at
                    FROM fn_update_ticket_status($1, $2, $3)
                    LIMIT 1
                `,
                    [ticketId, nuevoEstado, autor]
                );

                if (rows.length === 0) {
                    return sendError(reply, 404, 7203, "ticket no encontrado");
                }

                return sendResponse(reply, 200, 0, [
                    {
                        message: "Estado actualizado",
                        ticket: rows[0],
                    },
                ]);
            } catch (error) {
                request.log.error(error, "error al actualizar estado de ticket");
                return sendError(reply, 500, 7204, "no se pudo actualizar el estado del ticket");
            }
        }
    );

    app.patch(
        "/api/v1/tickets/:ticketId",
        {
            preHandler: requirePermission(jwtSecret, [
                "ticket_edit",
            ]),
        },
        async (request, reply) => {
            const ticketId = String(request.params?.ticketId || "").trim();
            if (!isUUID(ticketId)) {
                return sendError(reply, 400, 7701, "ticket_id invalido");
            }

            const body = request.body || {};
            const titulo = parseOptionalStringField(body, "titulo");
            const descripcion = parseOptionalStringField(body, "descripcion");
            const prioridad = parseOptionalStringField(body, "prioridad");
            const asignadoA = parseOptionalStringField(body, "asignado_a", "asignadoA");
            const fechaLimite = parseOptionalDateField(body, "fecha_limite", "fechaLimite");
            const autor = String(body.autor || "").trim() || getAuthorFromClaims(request.userClaims);

            if (!fechaLimite.valid) {
                return sendError(reply, 400, 7702, "fecha_limite invalida");
            }

            if (titulo.present && !titulo.value) {
                return sendError(reply, 400, 7703, "titulo no puede estar vacio");
            }

            if (descripcion.present && !descripcion.value) {
                return sendError(reply, 400, 7704, "descripcion no puede estar vacia");
            }

            if (prioridad.present && !prioridad.value) {
                return sendError(reply, 400, 7705, "prioridad no puede estar vacia");
            }

            if (!titulo.present && !descripcion.present && !prioridad.present && !asignadoA.present && !fechaLimite.present) {
                return sendError(reply, 400, 7706, "no hay campos para actualizar");
            }

            const scope = resolveAccessScope(request.userClaims);
            if (!scope.valid) {
                return sendError(reply, 401, 5002, "token invalido o expirado");
            }

            if (!scope.isAdmin) {
                const allowed = await canAccessTicket(pool, scope.userId, ticketId);
                if (!allowed) {
                    return sendError(reply, 404, 7707, "ticket no encontrado");
                }
            }

            const client = await pool.connect();
            try {
                await client.query("BEGIN");

                const currentResult = await client.query(
                    `
                    SELECT
                        id::text,
                        group_id::text,
                        titulo,
                        descripcion,
                        estado,
                        asignado_a,
                        prioridad,
                        fecha_creacion,
                        fecha_limite,
                        created_at,
                        updated_at
                    FROM tickets
                    WHERE id = $1::uuid
                    LIMIT 1
                `,
                    [ticketId]
                );

                if (currentResult.rows.length === 0) {
                    await client.query("ROLLBACK");
                    return sendError(reply, 404, 7707, "ticket no encontrado");
                }

                const current = currentResult.rows[0];

                const updates = [];
                const values = [];
                let paramIndex = 1;

                if (titulo.present) {
                    updates.push(`titulo = $${paramIndex++}`);
                    values.push(titulo.value);
                }

                if (descripcion.present) {
                    updates.push(`descripcion = $${paramIndex++}`);
                    values.push(descripcion.value);
                }

                if (prioridad.present) {
                    updates.push(`prioridad = $${paramIndex++}`);
                    values.push(prioridad.value);
                }

                if (asignadoA.present) {
                    updates.push(`asignado_a = $${paramIndex++}`);
                    values.push(asignadoA.value);
                }

                if (fechaLimite.present) {
                    updates.push(`fecha_limite = $${paramIndex++}`);
                    values.push(fechaLimite.value);
                }

                updates.push("updated_at = NOW()");

                values.push(ticketId);
                const updateResult = await client.query(
                    `
                    UPDATE tickets
                    SET ${updates.join(", ")}
                    WHERE id = $${paramIndex}::uuid
                    RETURNING
                        id::text,
                        group_id::text,
                        titulo,
                        descripcion,
                        estado,
                        asignado_a,
                        prioridad,
                        fecha_creacion,
                        fecha_limite,
                        created_at,
                        updated_at
                `,
                    values
                );

                const updated = updateResult.rows[0];

                const trackedChanges = [
                    ["Titulo", toHistoryValue(current.titulo), toHistoryValue(updated.titulo)],
                    ["Descripcion", toHistoryValue(current.descripcion), toHistoryValue(updated.descripcion)],
                    ["Prioridad", toHistoryValue(current.prioridad), toHistoryValue(updated.prioridad)],
                    ["Asignado", toHistoryValue(current.asignado_a), toHistoryValue(updated.asignado_a)],
                    ["Fecha limite", toHistoryValue(current.fecha_limite), toHistoryValue(updated.fecha_limite)],
                ];

                for (const [campo, anterior, nuevo] of trackedChanges) {
                    if (anterior !== nuevo) {
                        await client.query(
                            `SELECT fn_add_ticket_history($1::uuid, $2, $3, $4, $5)`,
                            [ticketId, campo, anterior, nuevo, autor]
                        );
                    }
                }

                await client.query("COMMIT");

                return sendResponse(reply, 200, 0, [
                    {
                        message: "Ticket actualizado",
                        ticket: updated,
                    },
                ]);
            } catch (error) {
                await client.query("ROLLBACK");
                request.log.error(error, "error al editar ticket");
                return sendError(reply, 500, 7708, "no se pudo actualizar el ticket");
            } finally {
                client.release();
            }
        }
    );

    app.post(
        "/api/v1/tickets/:ticketId/comments",
        { preHandler: requirePermission(jwtSecret, ["ticket_view"]) },
        async (request, reply) => {
            const ticketId = String(request.params?.ticketId || "").trim();
            if (!isUUID(ticketId)) {
                return sendError(reply, 400, 7301, "ticket_id invalido");
            }

            const body = request.body || {};
            const texto = String(body.texto || "").trim();
            const autor = String(body.autor || "").trim() || getAuthorFromClaims(request.userClaims);
            const fecha = normalizeDate(body.fecha);

            if (!texto) {
                return sendError(reply, 400, 7302, "texto es obligatorio");
            }

            if (body.fecha !== undefined && fecha === null) {
                return sendError(reply, 400, 7303, "fecha invalida");
            }

            try {
                const scope = resolveAccessScope(request.userClaims);
                if (!scope.valid) {
                    return sendError(reply, 401, 5002, "token invalido o expirado");
                }

                if (!scope.isAdmin) {
                    const allowed = await canAccessTicket(pool, scope.userId, ticketId);
                    if (!allowed) {
                        return sendError(reply, 404, 7005, "ticket no encontrado");
                    }
                }

                let result;
                if (fecha === null) {
                    result = await pool.query(
                        `SELECT fn_add_ticket_comment($1, $2, $3)::text AS id`,
                        [ticketId, autor, texto]
                    );
                } else {
                    result = await pool.query(
                        `SELECT fn_add_ticket_comment($1, $2, $3, $4)::text AS id`,
                        [ticketId, autor, texto, fecha]
                    );
                }

                return sendResponse(reply, 201, 0, [
                    {
                        message: "Comentario agregado",
                        id: result.rows[0]?.id || null,
                    },
                ]);
            } catch (error) {
                request.log.error(error, "error al agregar comentario");
                return sendError(reply, 500, 7304, "no se pudo agregar el comentario");
            }
        }
    );

    app.post(
        "/api/v1/tickets/:ticketId/history",
        { preHandler: requirePermission(jwtSecret, ["ticket_edit"]) },
        async (request, reply) => {
            const ticketId = String(request.params?.ticketId || "").trim();
            if (!isUUID(ticketId)) {
                return sendError(reply, 400, 7401, "ticket_id invalido");
            }

            const body = request.body || {};
            const campo = String(body.campo || "").trim();
            const valorAnterior = String(body.valor_anterior || body.valorAnterior || "").trim();
            const valorNuevo = String(body.valor_nuevo || body.valorNuevo || "").trim();
            const autor = String(body.autor || "").trim() || getAuthorFromClaims(request.userClaims);
            const fecha = normalizeDate(body.fecha);

            if (!campo || !valorNuevo) {
                return sendError(reply, 400, 7402, "campo y valor_nuevo son obligatorios");
            }

            if (body.fecha !== undefined && fecha === null) {
                return sendError(reply, 400, 7403, "fecha invalida");
            }

            try {
                const scope = resolveAccessScope(request.userClaims);
                if (!scope.valid) {
                    return sendError(reply, 401, 5002, "token invalido o expirado");
                }

                if (!scope.isAdmin) {
                    const allowed = await canAccessTicket(pool, scope.userId, ticketId);
                    if (!allowed) {
                        return sendError(reply, 404, 7005, "ticket no encontrado");
                    }
                }

                let result;
                if (fecha === null) {
                    result = await pool.query(
                        `SELECT fn_add_ticket_history($1, $2, $3, $4, $5)::text AS id`,
                        [ticketId, campo, valorAnterior, valorNuevo, autor]
                    );
                } else {
                    result = await pool.query(
                        `SELECT fn_add_ticket_history($1, $2, $3, $4, $5, $6)::text AS id`,
                        [ticketId, campo, valorAnterior, valorNuevo, autor, fecha]
                    );
                }

                return sendResponse(reply, 201, 0, [
                    {
                        message: "Historial agregado",
                        id: result.rows[0]?.id || null,
                    },
                ]);
            } catch (error) {
                request.log.error(error, "error al agregar historial");
                return sendError(reply, 500, 7404, "no se pudo agregar el historial");
            }
        }
    );

    app.delete(
        "/api/v1/tickets/:ticketId",
        {
            preHandler: requirePermission(jwtSecret, [
                "ticket_delete",
            ]),
        },
        async (request, reply) => {
            const ticketId = String(request.params?.ticketId || "").trim();
            if (!isUUID(ticketId)) {
                return sendError(reply, 400, 7801, "ticket_id invalido");
            }

            const scope = resolveAccessScope(request.userClaims);
            if (!scope.valid) {
                return sendError(reply, 401, 5002, "token invalido o expirado");
            }

            if (!scope.isAdmin) {
                const allowed = await canAccessTicket(pool, scope.userId, ticketId);
                if (!allowed) {
                    return sendError(reply, 404, 7802, "ticket no encontrado");
                }
            }

            const client = await pool.connect();
            try {
                await client.query("BEGIN");

                const exists = await client.query(`SELECT id::text FROM tickets WHERE id = $1::uuid LIMIT 1`, [ticketId]);
                if (exists.rows.length === 0) {
                    await client.query("ROLLBACK");
                    return sendError(reply, 404, 7802, "ticket no encontrado");
                }

                const deletedComments = await client.query(`DELETE FROM ticket_comments WHERE ticket_id = $1::uuid`, [ticketId]);
                const deletedHistory = await client.query(`DELETE FROM ticket_history WHERE ticket_id = $1::uuid`, [ticketId]);
                await client.query(`DELETE FROM tickets WHERE id = $1::uuid`, [ticketId]);

                await client.query("COMMIT");

                return sendResponse(reply, 200, 7800, [
                    {
                        message: "Ticket eliminado",
                        ticket_id: ticketId,
                        deleted_comments: deletedComments.rowCount,
                        deleted_history: deletedHistory.rowCount,
                    },
                ]);
            } catch (error) {
                await client.query("ROLLBACK");
                request.log.error(error, "error al eliminar ticket");
                return sendError(reply, 500, 7803, "no se pudo eliminar el ticket");
            } finally {
                client.release();
            }
        }
    );

    app.delete(
        "/api/v1/tickets/group/:groupId",
        { preHandler: requirePermission(jwtSecret, ["ticket_delete"]) },
        async (request, reply) => {
            const groupId = String(request.params?.groupId || "").trim();
            if (!isUUID(groupId)) {
                return sendError(reply, 400, 7501, "group_id invalido");
            }

            try {
                const scope = resolveAccessScope(request.userClaims);
                if (!scope.valid) {
                    return sendError(reply, 401, 5002, "token invalido o expirado");
                }

                if (!scope.isAdmin) {
                    const allowed = await canAccessGroup(pool, scope.userId, groupId);
                    if (!allowed) {
                        return sendError(reply, 403, 5003, "permisos insuficientes");
                    }
                }

                const { rows } = await pool.query(
                    `SELECT deleted_tickets FROM fn_delete_tickets_by_group_id($1::uuid)`,
                    [groupId]
                );

                return sendResponse(reply, 200, 7500, [
                    {
                        message: "Tickets del grupo eliminados",
                        group_id: groupId,
                        deleted_tickets: Number(rows[0]?.deleted_tickets || 0),
                    },
                ]);
            } catch (error) {
                request.log.error(error, "error al eliminar tickets por group_id");
                return sendError(reply, 500, 7502, "no se pudieron eliminar los tickets del grupo");
            }
        }
    );
};
