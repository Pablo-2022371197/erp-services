# Tickets Service (Fastify)

Microservicio HTTP en Node.js + Fastify para la gestion de tickets, comentarios e historial, respaldado por funciones SQL en PostgreSQL.

## Funcionalidad

El servicio permite:

- Crear tickets asociados a un grupo por nombre.
- Listar todos los tickets con conteo de comentarios e historial.
- Consultar un ticket por ID incluyendo comentarios e historial.
- Filtrar tickets por estado.
- Actualizar estado de ticket y registrar autor del cambio.
- Agregar comentarios a un ticket.
- Agregar registros manuales de historial.
- Editar ticket completo (titulo, descripcion, prioridad, asignacion y fecha limite).
- Eliminar ticket individual por ID.
- Filtrar tickets por `groupId` desde backend.
- Eliminar en lote todos los tickets de un grupo (`groupId`), incluyendo su informacion relacionada segun la funcion SQL.

Todas las respuestas usan envelope uniforme:

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": []
}
```

## Funciones SQL requeridas

Al iniciar, el servicio valida que existan estas firmas:

- `fn_create_ticket(text,text,text,text,text,text,timestamptz)`
- `fn_get_ticket_by_id(uuid)`
- `fn_get_all_tickets()`
- `fn_get_tickets_by_estado(text)`
- `fn_update_ticket_status(uuid,text,text)`
- `fn_add_ticket_comment(uuid,text,text,timestamptz)`
- `fn_add_ticket_history(uuid,text,text,text,text,timestamptz)`
- `fn_delete_tickets_by_group_id(uuid)`

Definiciones: `docs/functions_tickets.sql`.

## Seguridad JWT

Compatible con `users` y `groups`:

- Busca `access_token` en cookie primero.
- Si no existe, usa `Authorization: Bearer <token>`.
- Valida firma `HS256` y `tokenType = access`.
- Solo el correo `admin@erp.com` tiene acceso global a tickets (sin filtro por grupo).
- Para cualquier otro usuario, el backend restringe `/tickets` a los grupos donde ese usuario pertenece.

Codigos de seguridad:

- `5001`: token no proporcionado.
- `5002`: token invalido o expirado.
- `5003`: permisos insuficientes.

## Endpoints

Base path: `/api/v1/tickets`

- `GET /health`
- `GET /api/v1/tickets`
  Requiere permiso: `ticket_view`.
- `GET /api/v1/tickets/estado/:estado`
  Requiere permiso: `ticket_view`.
- `GET /api/v1/tickets/group/:groupId`
  Requiere permiso: `ticket_view`.
- `GET /api/v1/tickets/:ticketId`
  Requiere permiso: `ticket_view`.
- `POST /api/v1/tickets/create`
  Requiere permiso: `ticket_add`.
- `PATCH /api/v1/tickets/:ticketId`
  Requiere permiso: `ticket_edit`.
- `PATCH /api/v1/tickets/:ticketId/status`
  Requiere permiso: `ticket_edit_state`.
- `POST /api/v1/tickets/:ticketId/comments`
  Requiere permiso: `ticket_view`.
- `POST /api/v1/tickets/:ticketId/history`
  Requiere permiso: `ticket_edit`.
- `DELETE /api/v1/tickets/:ticketId`
  Requiere permiso: `ticket_delete`.
- `DELETE /api/v1/tickets/group/:groupId`
  Requiere permiso: `ticket_delete`.

Nota:
- El servicio no confia en `role` para acceso global a tickets.
- El acceso global se habilita exclusivamente para `admin@erp.com`.
- Para usuarios no admin global, todos los endpoints de tickets aplican filtro/autorizacion por pertenencia de grupo.

## Payloads de ejemplo

Crear ticket:

```json
{
  "group_nombre": "Equipo Azul",
  "titulo": "Error en login",
  "descripcion": "No permite iniciar sesion",
  "estado": "abierto",
  "asignado_a": "juan@empresa.com",
  "prioridad": "alta",
  "fecha_limite": "2026-05-01T18:00:00Z"
}
```

Actualizar estado:

```json
{
  "nuevo_estado": "en_progreso",
  "autor": "maria@empresa.com"
}
```

Editar ticket completo:

```json
{
  "titulo": "Error en login SSO",
  "descripcion": "Falla el callback en produccion",
  "prioridad": "critica",
  "asignado_a": "soporte@empresa.com",
  "fecha_limite": "2026-05-11T15:00:00Z",
  "autor": "lider@empresa.com"
}
```

Agregar comentario:

```json
{
  "autor": "maria@empresa.com",
  "texto": "Se inicio analisis",
  "fecha": "2026-04-09T12:00:00Z"
}
```

Agregar historial:

```json
{
  "campo": "prioridad",
  "valor_anterior": "media",
  "valor_nuevo": "alta",
  "autor": "maria@empresa.com",
  "fecha": "2026-04-09T12:00:00Z"
}
```

## Variables de entorno

- `APP_PORT` (default: `8082`)
- `APP_HOST` (default: `127.0.0.1`)
- `DATABASE_URL` (opcional, tiene prioridad)
- `DB_HOST`
- `DB_PORT`
- `DB_USER`
- `DB_PASSWORD`
- `DB_NAME`
- `DB_SSLMODE` (`disable` por defecto)
- `JWT_SECRET`
- `JWT_ISSUER`

## Estandar de permisos en DB

Para alinear codigos legacy al estandar underscore, ejecuta:

- `users/db/normalize_ticket_permission_codes.sql`

Codigos canonicos de tickets:

- `ticket_view`
- `ticket_add`
- `ticket_edit`
- `ticket_edit_state`
- `ticket_delete`

## Ejecutar

Desde la carpeta `tickets`:

```bash
npm install
npm run dev
```

Servidor por defecto: `http://127.0.0.1:8082`.
