# JWT en Groups Service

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
JWT_ISSUER=groups-service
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
6. Si expira el access token, el cliente llama `POST /api/v1/refresh`.
7. El servidor valida el refresh token y rota ambos tokens.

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

## Permisos

El endpoint `POST /api/v1/add-user` esta protegido por permisos.

Regla actual:

- Permite acceso si:
  - `role == admin`, o
  - el token tiene al menos uno de: `users.create`, `users.admin`

Los permisos vienen desde `fn_login` (campo `permission_codes`) y se incluyen en los claims del JWT.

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
