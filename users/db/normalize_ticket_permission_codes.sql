-- Normaliza codigos de permisos de tickets a un unico estandar underscore.
-- Estandar destino:
--   ticket_view
--   ticket_add
--   ticket_edit
--   ticket_edit_state
--   ticket_delete

BEGIN;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TEMP TABLE tmp_permission_code_map (
    old_code TEXT PRIMARY KEY,
    new_code TEXT NOT NULL
) ON COMMIT DROP;

INSERT INTO tmp_permission_code_map (old_code, new_code)
VALUES
    ('tickets_view', 'ticket_view'),
    ('tickets_add', 'ticket_add'),
    ('tickets_edit', 'ticket_edit'),
    ('tickets_delete', 'ticket_delete'),
    ('tickets.create', 'ticket_add'),
    ('tickets.edit', 'ticket_edit'),
    ('tickets.delete', 'ticket_delete'),
    ('tickets.status.update', 'ticket_edit_state'),
    ('tickets.comments.add', 'ticket_view'),
    ('tickets.history.add', 'ticket_edit');

-- Asegura que existan los codigos canonicos.
INSERT INTO permissions (id, code, description)
SELECT gen_random_uuid(), x.code, x.description
FROM (
    VALUES
        ('ticket_view', 'Permite ver tickets y agregar comentarios'),
        ('ticket_add', 'Permite crear tickets'),
        ('ticket_edit', 'Permite editar tickets y gestionar historial'),
        ('ticket_edit_state', 'Permite cambiar estado de tickets'),
        ('ticket_delete', 'Permite eliminar tickets')
) AS x(code, description)
WHERE NOT EXISTS (
    SELECT 1
    FROM permissions p
    WHERE p.code = x.code
);

-- Reasigna permission_ids de usuarios: agrega el nuevo y elimina el viejo.
WITH mapped AS (
    SELECT oldp.id AS old_id, newp.id AS new_id
    FROM tmp_permission_code_map m
    JOIN permissions oldp ON oldp.code = m.old_code
    JOIN permissions newp ON newp.code = m.new_code
)
UPDATE users u
SET permission_ids = (
    SELECT COALESCE(array_agg(DISTINCT pid), '{}'::uuid[])
    FROM (
        SELECT pid
        FROM unnest(COALESCE(u.permission_ids, '{}'::uuid[])) AS pid
        WHERE pid NOT IN (SELECT old_id FROM mapped)

        UNION

        SELECT m.new_id
        FROM mapped m
        WHERE m.old_id = ANY(COALESCE(u.permission_ids, '{}'::uuid[]))
    ) ids
)
WHERE EXISTS (
    SELECT 1
    FROM mapped m
    WHERE m.old_id = ANY(COALESCE(u.permission_ids, '{}'::uuid[]))
);

-- Elimina codigos legacy solo si ya no estan referenciados.
WITH mapped AS (
    SELECT oldp.id AS old_id
    FROM tmp_permission_code_map m
    JOIN permissions oldp ON oldp.code = m.old_code
)
DELETE FROM permissions p
WHERE p.id IN (SELECT old_id FROM mapped)
  AND NOT EXISTS (
      SELECT 1
      FROM users u
      WHERE p.id = ANY(COALESCE(u.permission_ids, '{}'::uuid[]))
  );

COMMIT;
