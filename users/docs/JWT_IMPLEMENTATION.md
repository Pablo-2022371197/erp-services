# JWT en Users Service

Este documento describe la implementacion actual de JWT en el microservicio y como consumirla.

## Objetivo

- Validar token de acceso.
- Validar permisos para endpoints protegidos.
- Usar cookies `HttpOnly` + `Secure`.
- Manejar `access token` de vida corta y `refresh token` de vida larga.

## Variables de entorno JWT

Define estas variables en `.env`:

```env
JWT_SECRET=CAMBIA_ESTE_VALOR
JWT_ISSUER=users-service
JWT_AUDIENCE=erp-clients
JWT_ACCESS_MINUTES=15
JWT_REFRESH_MINUTES=10080
JWT_COOKIE_SECURE=true
```

Notas:

- `JWT_COOKIE_SECURE=true` requiere HTTPS.
- En local sin HTTPS puedes usar `false` temporalmente.

## Flujo implementado

1. El cliente hace login (`POST /api/v1/login`).
2. El servidor valida credenciales con `fn_login`.
3. El servidor genera:
   - `access_token` (corto)
   - `refresh_token` (largo)
4. Ambos tokens se envian en cookies `HttpOnly` + `Secure` + `SameSite=Strict`.
5. Para endpoints protegidos se valida `access_token`.
  - Firma, expiracion, `iss`, `aud` y `jti`.
6. Si expira el access token, el cliente llama `POST /api/v1/refresh`.
7. El servidor valida el refresh token y rota ambos tokens.
8. En logout, los `jti` de access y refresh token se registran en lista de revocacion.

## Endpoints JWT

### Login

- Ruta: `POST /api/v1/login`
- Body:

```json
{
  "email": "user@mail.com",
  "password": "123456"
}
```

- Resultado:
  - Set-Cookie de `access_token`
  - Set-Cookie de `refresh_token`
  - JSON con `token` (access token)

### Refresh

- Ruta: `POST /api/v1/refresh`
- Requiere cookie `refresh_token`
- Resultado:
  - Rota `access_token`
  - Rota `refresh_token`
  - Devuelve nuevo access token en JSON

### Logout

- Ruta: `POST /api/v1/logout`
- Resultado:
  - Limpia cookies de auth (`MaxAge=-1`)
  - Revoca `jti` de tokens vigentes en servidor

### Perfil autenticado

- Ruta: `GET /api/v1/me`
- Requiere cookie `access_token` valida (HttpOnly)
- Resultado:
  - Devuelve el perfil del usuario autenticado
  - Incluye `permissionCodes` actuales

### Actualizar perfil autenticado

- Ruta: `PATCH /api/v1/me`
- Requiere cookie `access_token` valida (HttpOnly)
- Solo permite actualizar campos de perfil basicos (no email, password, rol ni permisos)

## Permisos

El endpoint `POST /api/v1/add-user` esta protegido por permisos.

Fuente unica de permisos:

- Los permisos siempre se validan contra base de datos por `userId` (sub del JWT).
- No se confia en permisos enviados por cliente ni en claims locales para autorizar.

Consulta de autorizacion por request:

```sql
SELECT p.code
FROM users u
JOIN permissions p ON p.id = ANY(u.permission_ids)
WHERE u.id = $1
ORDER BY p.code;
```

Mapa ruta-permiso actual:

- `PATCH /users/me` -> `user_edit` o `user_edit_profile`
- `POST /users/add-user` -> `user_add`
- `PATCH /users/:id/permissions` -> `users_edit` (reservado para endpoint admin)

Patron usado:

- `RequireAuth()` para identidad.
- `RequirePermission(...)` para acciones sensibles.

## JSON Schema

Schemas disponibles:

- Login response: `docs/login-response.schema.json`
- Refresh response: `docs/refresh-response.schema.json`
- JWT claims: `docs/jwt-claims.schema.json`

Estos schemas permiten validar contrato de respuestas y estructura de claims.

## Ejemplos con curl

### 1. Login y guardar cookies

```bash
curl -i -c cookies.txt -X POST http://127.0.0.1:8080/api/v1/login \
  -H "Content-Type: application/json" \
  -d '{"email":"user@mail.com","password":"123456"}'
```

### 2. Consumir endpoint protegido con cookies

```bash
curl -i -b cookies.txt -X POST http://127.0.0.1:8080/api/v1/add-user \
  -H "Content-Type: application/json" \
  -d '{"name":"Nuevo","email":"nuevo@mail.com","password":"123456","role":"user"}'
```

### 3. Renovar tokens

```bash
curl -i -b cookies.txt -c cookies.txt -X POST http://127.0.0.1:8080/api/v1/refresh
```

### 4. Logout

```bash
curl -i -b cookies.txt -X POST http://127.0.0.1:8080/api/v1/logout
```

### 5. Obtener perfil autenticado

```bash
curl -i -b cookies.txt -X GET http://127.0.0.1:8080/api/v1/me
```

### 6. Actualizar perfil autenticado

```bash
curl -i -b cookies.txt -X PATCH http://127.0.0.1:8080/api/v1/me \
  -H "Content-Type: application/json" \
  -d '{"name":"Admin ERP","phone":"+52 9999999999","city":"Quito"}'
```
