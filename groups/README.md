# Groups Service (Go)

Microservicio HTTP en Go para gestionar grupos y miembros usando funciones SQL en PostgreSQL.

## Que hace este servicio

El servicio permite:

- Crear grupos.
- Agregar miembros a un grupo existente.
- Consultar grupos con sus miembros.

Todas las respuestas siguen un envelope uniforme:

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": []
}
```

## Dependencias de base de datos

El servicio requiere estas funciones SQL:

- fn_create_group_v2(text,text,text,text)
- fn_create_group(text,text,text,integer,integer,text)
- fn_delete_group(uuid)
- fn_add_group_member_by_ids(uuid,uuid)
- fn_add_group_member(text,text)
- fn_get_group_with_members_by_id(uuid)
- fn_get_groups_with_members()
- fn_get_groups_with_members_by_user_id(uuid)

Las definiciones están en db/functions_groups.sql.

Durante el arranque, el servicio valida que esas funciones existan. Si falta alguna, no inicia.

## Flujo interno de funcionamiento

1. main.go carga variables de entorno y abre conexión a PostgreSQL.
2. internal/database/EnsureSchema valida funciones SQL requeridas.
3. internal/routes registra endpoints y middlewares de seguridad.
4. internal/middleware valida JWT y permisos.
5. internal/handlers ejecuta las funciones SQL y devuelve respuestas JSON.

## Seguridad (auth y permisos)

El servicio espera un access token JWT válido (cookie access_token o header Authorization: Bearer ...).

Reglas actuales:

- GET /api/v1/groups: requiere groups_view o groups_admin.
- GET /api/v1/groups/{groupId}: requiere group_view o groups_view (o groups_admin).
- GET /api/v1/groups/mine: requiere group_view o groups_view (o groups_admin).
- POST /api/v1/groups/create: requiere groups_add o groups_edit (o groups_admin).
- POST /api/v1/groups/add-member: requiere group_add o groups_edit (o groups_admin).
- PATCH /api/v1/groups/{groupId}: requiere groups_edit (o role admin).
- DELETE /api/v1/groups/{groupId}: requiere groups_delete (o groups_admin / role admin).

Nota: si role=admin en el token, el middleware permite acceso aunque no tenga el permiso puntual.

## Endpoints

Base URL directa del servicio: http://127.0.0.1:8081

### 1) Crear grupo

- Metodo: POST
- Ruta: /api/v1/groups/create
- Permisos: groups_add o groups_edit (o groups_admin)

Body:

```json
{
  "nombre": "Equipo Azul",
  "nivel": "senior",
  "autor": "Carlos",
  "integrantes": 5,
  "tickets": 12,
  "descripcion": "Equipo de soporte",
  "member_ids": [
    "d8eca9e2-240f-4268-a938-c74176e2575b",
    "0b1f96e0-4d7d-4a6a-bff7-1f31ef7d3df5"
  ]
}
```

Nota:

- Los campos integrantes y tickets se aceptan por compatibilidad pero el backend los ignora.
- Al crear, el backend inserta el registro en groups y los miembros seleccionados en group_members (si se envian).
- El campo integrantes en groups se sincroniza automaticamente con la cantidad real de filas en group_members.
- Tambien se aceptan variantes para miembros seleccionados: selected_member_ids, miembros, members, selectedMembers.

### 2) Agregar miembro al grupo

- Metodo: POST
- Ruta: /api/v1/groups/add-member
- Permisos: group_add o groups_edit (o groups_admin)

Body recomendado (v2, por IDs):

```json
{
  "group_id": "16a741cf-5b82-4df2-9856-b7b778b3340a",
  "user_id": "d8eca9e2-240f-4268-a938-c74176e2575b"
}
```

Body legacy (compatibilidad temporal):

```json
{
  "group_nombre": "Equipo Azul",
  "user_name": "Juan Perez"
}
```

Compatibilidad temporal:

- Tambien se aceptan groupNombre y userName.

### 3) Listar grupos con miembros

- Metodo: GET
- Ruta: /api/v1/groups
- Requiere: permiso groups_view (o groups_admin)

### 4) Obtener un grupo especifico por id

- Metodo: GET
- Ruta: /api/v1/groups/{groupId}
- Requiere: permiso group_view o groups_view (o groups_admin)
- Devuelve el grupo solicitado con todos sus miembros en el campo miembros.
- Formato de respuesta: data es un objeto unico (no arreglo).

Respuesta ejemplo para este endpoint:

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": {
    "id": "16a741cf-5b82-4df2-9856-b7b778b3340a",
    "nombre": "Development Team",
    "nivel": "Avanzado",
    "autor": "Carlos Mendoza",
    "integrantes": 5,
    "tickets": 45,
    "descripcion": "Equipo encargado del desarrollo",
    "miembros": [
      {
        "name": "Juan Lopez",
        "user_id": "d8eca9e2-240f-4268-a938-c74176e2575b"
      }
    ]
  }
}
```

### 5) Listar grupos del usuario autenticado

- Metodo: GET
- Ruta: /api/v1/groups/mine
- Requiere: permiso group_view o groups_view (o groups_admin)
- Devuelve solo los grupos donde pertenece el usuario del token.

Respuesta ejemplo:

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": [
    {
      "id": "16a741cf-5b82-4df2-9856-b7b778b3340a",
      "nombre": "Development Team",
      "nivel": "Avanzado",
      "autor": "Carlos Mendoza",
      "integrantes": 5,
      "tickets": 45,
      "descripcion": "Equipo encargado del desarrollo",
      "miembros": [
        {
          "name": "Juan Lopez",
          "user_id": "d8eca9e2-240f-4268-a938-c74176e2575b"
        }
      ]
    }
  ]
}
```

### 6) Eliminar grupo

- Metodo: DELETE
- Ruta: /api/v1/groups/{groupId}
- Requiere: permiso groups_delete (o groups_admin / role admin)
- Efecto: elimina el grupo, sus filas en group_members y todos los tickets asociados a ese group_id (incluyendo comentarios e historial de esos tickets).

## Codigos de error mas comunes

Errores de middleware:

- 5001: token no proporcionado (401).
- 5002: token invalido o expirado (401).
- 5003: permisos insuficientes (403).

Errores de handlers:

- 6001: JSON invalido al crear grupo.
- 6002: campos obligatorios faltantes al crear grupo.
- 6003: fallo creando grupo en DB.
- 6101: JSON invalido al agregar miembro.
- 6102: faltan campos requeridos (IDs incompletos o request vacio).
- 6104: alta idempotente (el usuario ya pertenecia al grupo).
- 6105: grupo no encontrado.
- 6106: usuario no encontrado.
- 6107: UUID invalido en group_id/user_id.
- 6103: fallo agregando miembro en DB.
- 6201/6202/6203: fallos al consultar o procesar listado global.
- 6204: token sin identidad de usuario para /groups/mine.
- 6205/6206: fallos al consultar o procesar /groups/mine.
- 6199: error interno eliminando/actualizando grupo.
- 2200: eliminacion de grupo completada.

## Variables de entorno

Configura .env (o variables del sistema):

- APP_PORT (default habitual: 8081)
- DB_HOST
- DB_PORT
- DB_USER
- DB_PASSWORD
- DB_NAME
- DB_SSLMODE
- JWT_SECRET
- JWT_ISSUER
- JWT_ACCESS_MINUTES
- JWT_REFRESH_MINUTES
- JWT_COOKIE_SECURE

## Ejecucion local

Desde la carpeta groups:

```bash
go mod tidy
go run .
```

## Uso por API Gateway

Si usas el gateway en puerto 3000, las rutas publicas quedan asi:

- GET /groups -> /api/v1/groups
- GET /groups/:groupId -> /api/v1/groups/:groupId
- GET /groups/mine -> /api/v1/groups/mine
- POST /groups/create -> /api/v1/groups/create
- POST /groups/add-member -> /api/v1/groups/add-member
- PATCH /groups/:groupId -> /api/v1/groups/:groupId
- DELETE /groups/:groupId -> /api/v1/groups/:groupId

## Pruebas rapidas con curl

Sin token (debe devolver 401):

```bash
curl -i http://127.0.0.1:8081/api/v1/groups
```

Con token por header:

```bash
curl -i http://127.0.0.1:8081/api/v1/groups \
  -H "Authorization: Bearer TU_ACCESS_TOKEN"
```

Mis grupos con token por header:

```bash
curl -i http://127.0.0.1:8081/api/v1/groups/mine \
  -H "Authorization: Bearer TU_ACCESS_TOKEN"
```

Crear grupo con token:

```bash
curl -i -X POST http://127.0.0.1:8081/api/v1/groups/create \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer TU_ACCESS_TOKEN" \
  -d '{"nombre":"Equipo QA","nivel":"Intermedio","autor":"Ana","integrantes":3,"tickets":10,"descripcion":"Pruebas"}'
```

Agregar miembro por IDs con token:

```bash
curl -i -X POST http://127.0.0.1:8081/api/v1/groups/add-member \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer TU_ACCESS_TOKEN" \
  -d '{"group_id":"16a741cf-5b82-4df2-9856-b7b778b3340a","user_id":"d8eca9e2-240f-4268-a938-c74176e2575b"}'
```
