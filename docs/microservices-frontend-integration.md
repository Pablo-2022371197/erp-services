# Integracion Frontend con Microservicios ERP

## 1. Objetivo
Esta guia define como consumir correctamente los microservicios del ERP desde frontend, usando el API Gateway como punto unico de entrada.

## 2. Arquitectura y URLs
- Frontend (Angular): http://127.0.0.1:4200 o http://localhost:4200
- API Gateway: http://127.0.0.1:3000
- Users service (interno): http://127.0.0.1:8080
- Groups service (interno): http://127.0.0.1:8081
- Tickets service (interno): http://127.0.0.1:8082

Regla recomendada:
- El frontend debe consumir solo el Gateway (puerto 3000), no los servicios internos.

## 3. Formato de respuesta estandar
Los tres microservicios responden con envelope uniforme:

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": []
}
```

Errores tambien conservan el mismo formato.

## 4. Autenticacion y sesion
## 4.1 Login
Endpoint publico (via gateway):
- POST /users/login

Contrato:
- Responde 200 y devuelve access token en data[0].token.
- Tambien emite cookies HttpOnly (access_token y refresh_token) via Set-Cookie.

## 4.2 Refresh
Endpoint publico:
- POST /users/refresh

Contrato:
- Lee refresh_token desde cookie HttpOnly.
- Si cookie valida, devuelve nuevo access token en data[0].token y rota cookies.
- Si falta o es invalida, responde 401 (esperado).

## 4.3 Perfil
Endpoint protegido:
- GET /users/me

Contrato actual:
- Acepta access token por cookie access_token.
- Acepta tambien Authorization: Bearer <token>.

## 4.4 Logout
Endpoint:
- POST /users/logout

Contrato:
- Revoca y limpia cookies de sesion.

## 4.5 Reglas frontend importantes
- En requests autenticadas, enviar withCredentials: true.
- No disparar refresh en pantalla de login antes de autenticar.
- Si /users/refresh devuelve 401 sin sesion previa, manejarlo de forma silenciosa (sin toast de error global).
- Excluir de auto-refresh: /users/login, /users/refresh, /users/forgot-password, /users/reset-password.

## 5. CORS y credenciales (Gateway)
El gateway esta configurado para:
- Origins permitidos: http://localhost:4200, http://127.0.0.1:4200
- Access-Control-Allow-Credentials: true
- Headers permitidos: Content-Type, Authorization
- Metodos: GET, POST, PATCH, PUT, DELETE, OPTIONS

El gateway es la fuente principal de CORS y reenvia cookies al navegador.

## 6. Endpoints publicos por microservicio (via Gateway)
## 6.1 Users (prefijo /users)
Publicos:
- POST /users/register
- POST /users/login
- POST /users/forgot-password
- POST /users/reset-password
- POST /users/refresh
- POST /users/logout

Protegidos:
- GET /users/me
- PATCH /users/me
- GET /users
- GET /users/:id
- PATCH /users/:id
- PATCH /users/:id/permissions
- POST /users
- POST /users/add-user

Permisos relevantes:
- GET /users -> users_view
- POST /users y POST /users/add-user -> user_add
- PATCH /users/:id/permissions -> users_edit
- PATCH /users/me -> user_edit o user_edit_profile

## 6.2 Groups (prefijo /groups)
Protegidos:
- GET /groups
- GET /groups/:groupId
- GET /groups/mine
- POST /groups/create
- POST /groups/add-member
- PATCH /groups/:groupId
- DELETE /groups/:groupId

Permisos relevantes:
- groups_view, group_view, groups_add, group_add, groups_edit, groups_delete, groups_admin

Notas:
- role=admin tiene bypass de permisos en middleware.
- Acepta token por Bearer o cookie access_token.

## 6.3 Tickets (prefijo /tickets)
Protegidos:
- GET /tickets
- GET /tickets/estado/:estado
- GET /tickets/group/:groupId
- GET /tickets/:ticketId
- POST /tickets/create
- PATCH /tickets/:ticketId/status
- PATCH /tickets/:ticketId
- POST /tickets/:ticketId/comments
- POST /tickets/:ticketId/history
- DELETE /tickets/:ticketId
- DELETE /tickets/group/:groupId

Permisos relevantes:
- ticket_view, ticket_add, ticket_edit_state, ticket_edit, ticket_delete

Notas:
- Acceso global a tickets solo para el usuario con email admin@erp.com.
- Cualquier otro usuario solo puede ver y operar tickets de grupos donde es miembro.
- Acepta token por Bearer o cookie access_token.

## 7. Recuperacion de contrasena
Flujo:
1. Front hace POST /users/forgot-password con:
   - email
   - resetUrlBase (ejemplo: http://localhost:4200/auth/reset-password)
2. Users genera token de un solo uso en DB y envia correo SMTP.
3. Front recibe enlace con token y email en query.
4. Front hace POST /users/reset-password con token, newPassword, confirmPassword (y opcional email).

Nota:
- El backend normaliza resetUrlBase para usar localhost cuando llega 127.0.0.1.

## 8. Configuracion recomendada frontend
- Base URL unica: http://127.0.0.1:3000
- Interceptor auth:
  - Adjuntar Authorization Bearer si existe token en memoria.
  - En 401 de endpoints protegidos, intentar una sola vez POST /users/refresh con withCredentials.
  - Si refresh falla con 401, limpiar sesion local y redirigir a login sin toast ruidoso.
- Para login/register/forgot/reset: no forzar refresh automatico.

## 9. Checklist rapido de validacion
1. POST /users/login devuelve 200 y data[0].token.
2. En Network del navegador se ve Set-Cookie de access_token y refresh_token.
3. GET /users/me devuelve 200 con token valido (cookie o Bearer).
4. POST /users/refresh devuelve 200 cuando existe refresh_token valido.
5. GET /groups y GET /tickets responden 200 con token y permisos correctos.
6. POST /users/forgot-password devuelve 200 y dispara envio SMTP si esta configurado.

## 10. Hallazgos y ajuste aplicado en esta revision
Se corrigio una inconsistencia de integracion en users-service:
- users/internal/middleware/auth.go ahora acepta Authorization Bearer ademas de cookie access_token.

Con esto, users queda alineado con groups y tickets en el mecanismo de autenticacion para endpoints protegidos.
