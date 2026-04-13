# Groups Service: Auditoria y ajustes requeridos

## 1. Que esta bien

1. Envelope uniforme de respuesta (`statusCode`, `intOpCode`, `data`).
2. Validacion de funciones SQL al arranque (`EnsureSchema`) para evitar levantar con esquema incompleto.
3. Separacion clara por capas (routes, middleware, handlers, database).
4. Uso de JWT por cookie o header, compatible con gateway y clientes HTTP.
5. Endpoints basicos cubren el flujo minimo del dominio (crear, agregar miembro, listar).

## 2. Problemas detectados (impacto real)

### 2.1. Desalineacion de permisos (CRITICO)

El microservicio documenta permisos tipo `groups.create`, `groups.members.add` y `groups.admin`, pero en la base actual (`permissions.code`) se usan codigos tipo:

- `groups_view`
- `group_view`
- `groups_add`
- `group_add`
- `groups_edit`
- `groups_delete`

Impacto:

- El backend puede autorizar/denegar distinto a lo que espera el frontend.
- Un usuario puede ver opciones incorrectas o perder acceso valido.

### 2.2. GET /groups con solo autenticacion (ALTO)

Actualmente `GET /api/v1/groups` solo requiere token valido.

Impacto:

- Cualquier usuario autenticado podria ver todos los grupos, incluso sin permiso de vista global.
- Se rompe el modelo de minimo privilegio.

### 2.3. API de miembros por nombre de grupo y nombre de usuario (ALTO)

`POST /groups/add-member` usa `group_nombre` y `user_name`.

Impacto:

- Colisiones por nombres repetidos o cambios de nombre.
- Riesgo de asignaciones incorrectas.
- Dificulta trazabilidad y auditoria.

### 2.4. Creacion de grupo acepta `integrantes` y `tickets` desde cliente (ALTO)

`POST /groups/create` hoy permite que cliente envie contadores.

Impacto:

- Datos manipulables por cliente.
- Inconsistencia con triggers/contadores del esquema.

### 2.5. SQL de `fn_add_group_member` sin control de duplicados explicito (MEDIO)

La PK de `group_members` evita duplicados, pero no hay contrato idempotente.

Impacto:

- Errores 500/409 no controlados segun implementacion actual.
- Mala experiencia en reintentos.

### 2.6. Ruta de funciones SQL en doc no coincide con repo (BAJO)

La descripcion dice `db/functions_groups.sql`, pero el repo actual usa `database/functions_groups.sql`.

## 3. Cambios requeridos en backend

## 3.1. Estandarizar permisos a codigos de base de datos

Actualizar middleware de autorizacion para usar codigos reales (`permissions.code`) y no aliases con punto.

Matriz recomendada:

- `GET /api/v1/groups`: `groups_view` o `groups_admin` (si existe) o `role=admin`
- `GET /api/v1/groups/mine`: autenticado + (`group_view` o `groups_view`)
- `POST /api/v1/groups/create`: `groups_add` o `groups_edit` o `role=admin`
- `POST /api/v1/groups/add-member`: `group_add` o `groups_edit` o `role=admin`

Nota: si no existe `groups_admin` en DB, eliminarlo del middleware/documentacion.

## 3.2. Separar listado global y listado del usuario

Agregar endpoint:

- `GET /api/v1/groups/mine`

Comportamiento:

- Responder solo grupos donde el usuario autenticado pertenece.
- Usar claim estable (`sub`/`user_id`/`email`) para filtrar.

## 3.3. Endpoints de escritura por IDs (mantener compat temporal)

Recomendado:

- `POST /api/v1/groups/add-member` aceptar primario:
- `group_id` (UUID)
- `user_id` (UUID)

Compat temporal:

- Seguir aceptando `group_nombre` y `user_name`, pero resolver a IDs internamente y marcarlo como deprecado.

## 3.4. No aceptar contadores de negocio desde cliente

En `POST /api/v1/groups/create`:

- Ignorar `integrantes` y `tickets` enviados por cliente.
- Persistir siempre `integrantes=0` y `tickets=0` al crear.
- Dejar que triggers/operaciones de miembros y tickets manejen esos contadores.

## 3.5. Hacer add-member idempotente

Implementar insercion con `ON CONFLICT DO NOTHING` o capturar violacion de PK y devolver exito idempotente.

Respuesta sugerida:

- Si ya existia, `statusCode=200`, `intOpCode` de idempotencia, mensaje claro en `data`.

## 3.6. Fortalecer middleware de admin override

Si se mantiene regla `role=admin`:

- Validar firma JWT, issuer y expiracion antes del bypass.
- Ideal: fallback por permiso explicito (`groups_admin`) ademas de role.

## 4. Ajustes SQL recomendados

## 4.1. Nueva funcion de creacion segura (sin contadores del cliente)

Agregar funcion nueva (o versionar):

- `fn_create_group_v2(p_nombre text, p_nivel text, p_autor text, p_descripcion text)`

Regla:

- Inserta `integrantes=0` y `tickets=0` internamente.

## 4.2. Nueva funcion para agregar miembro por IDs

Agregar:

- `fn_add_group_member_by_ids(p_group_id uuid, p_user_id uuid)`

Regla:

- Insert idempotente (`ON CONFLICT DO NOTHING`).

## 4.3. Mantener funciones legacy con deprecacion

Mantener temporalmente:

- `fn_add_group_member(p_group_nombre text, p_user_name text)`

Pero usarla solo para compatibilidad y migrar clientes a IDs.

## 5. Cambios en handlers (Go) por endpoint

## 5.1. GET /api/v1/groups

- Requerir permiso `groups_view` (o admin valido).
- Retornar listado completo.

## 5.2. GET /api/v1/groups/mine (nuevo)

- Tomar `user_id` o `email` del token.
- Retornar solo grupos del usuario.

## 5.3. POST /api/v1/groups/create

- Validar `nombre`, `nivel`, `autor`.
- No confiar en `integrantes`, `tickets` del request.
- Llamar funcion SQL v2.

## 5.4. POST /api/v1/groups/add-member

- Priorizar `group_id` + `user_id`.
- Soporte temporal a `group_nombre` + `user_name`.
- Respuesta idempotente si miembro ya existia.

## 6. Ajustes de documentacion requeridos

1. Cambiar nombres de permisos de formato punto a formato underscore segun DB real.
2. Documentar endpoint nuevo `GET /api/v1/groups/mine`.
3. Marcar campos legacy (`group_nombre`, `user_name`, `integrantes`, `tickets`) como deprecados o ignorados.
4. Corregir ruta de SQL a `database/functions_groups.sql`.

## 7. Prioridad de implementacion

1. Critico inmediato: permisos alineados + proteccion de `GET /groups`.
2. Alto: create sin contadores del cliente + add-member por IDs.
3. Alto: endpoint `/groups/mine`.
4. Medio: idempotencia explicita y codigos de error refinados.
5. Bajo: limpieza final de compat legacy y actualizacion de docs externas.

## 8. Verificacion sugerida (smoke tests)

1. Usuario con `group_view` pero sin `groups_view`:
- `GET /groups` => 403
- `GET /groups/mine` => 200

2. Usuario con `groups_view`:
- `GET /groups` => 200 con todos los grupos

3. Usuario con `user_edit` solamente:
- No debe acceder a endpoints de gestion de grupos ni usuarios administrativos.

4. `POST /groups/create` con `integrantes` y `tickets` enviados:
- Backend ignora esos valores y crea en 0.

5. `POST /groups/add-member` repetido:
- Segunda llamada no rompe; responde idempotente.
