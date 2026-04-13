# Guia Operativa: Microservicio Users para Registro

## 1. Objetivo
Este documento define como debe comportarse el microservicio de users para que el registro funcione correctamente desde el frontend Angular a traves del API Gateway.

## 2. Flujo esperado
1. Frontend envia POST /users/register al API Gateway.
2. Gateway enruta la solicitud al users-service.
3. Users-service valida datos, crea usuario y credenciales.
4. Users-service responde con contrato estandar.
5. Frontend muestra mensaje de exito o error.

## 3. Contrato de respuesta estandar
Todas las respuestas deben usar el mismo sobre:

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": [
    {
      "message": "Operacion exitosa"
    }
  ]
}
```

Regla:
- statusCode: codigo HTTP real.
- intOpCode: codigo interno de negocio.
- data: arreglo con objetos de resultado o error.

## 4. Endpoint obligatorio para registro
### POST /users/register

Request body minimo recomendado:

```json
{
  "name": "Juan Perez",
  "email": "juan.perez@example.com",
  "password": "Password123!",
  "role": "Usuario",
  "department": "Tecnologia"
}
```

Campos minimos:
- name: requerido, longitud 3 a 120.
- email: requerido, formato valido, normalizar a lowercase.
- password: requerido, politica fuerte.

Campos opcionales:
- role, department, phone, status, address, city, country, bio, linkedin, github.
- permissions: si no llega, asignar permisos por defecto.

Success response sugerida:

```json
{
  "statusCode": 201,
  "intOpCode": 0,
  "data": [
    {
      "userId": "7f99f5bf-3f4a-4e5a-9ef4-4d21cf0c4ca0",
      "message": "Usuario registrado correctamente"
    }
  ]
}
```

## 5. Reglas tecnicas minimas para que funcione
1. Hash de password obligatorio (bcrypt o argon2). Nunca guardar password en texto plano.
2. Email unico con indice UNIQUE en base de datos.
3. Registro transaccional: crear user y credenciales en una sola transaccion.
4. Rollback completo si falla cualquier paso.
5. Validar duplicados antes de insertar (o capturar error de UNIQUE).
6. Asignar permisos por defecto cuando no se envian en el registro.

## 6. Mapa de errores recomendado
- intOpCode 1001: email ya registrado (HTTP 409).
- intOpCode 1002: validacion fallida (HTTP 400).
- intOpCode 1003: payload invalido (HTTP 422).
- intOpCode 1099: error interno (HTTP 500).

Error response sugerida:

```json
{
  "statusCode": 409,
  "intOpCode": 1001,
  "data": [
    {
      "message": "El email ya se encuentra registrado"
    }
  ]
}
```

## 7. CORS y credenciales (obligatorio)
Como el frontend usa withCredentials: true, el gateway o users-service debe devolver:
- Access-Control-Allow-Origin: origen exacto (ejemplo http://localhost:4200).
- Access-Control-Allow-Credentials: true.

No usar wildcard en origen cuando hay credenciales.

Metodos permitidos:
- GET, POST, PATCH, PUT, DELETE, OPTIONS.

Headers permitidos:
- Content-Type, Authorization.

## 8. Cookies JWT y relacion con registro
- El registro puede solo crear cuenta (sin loguear).
- El login debe setear cookies HttpOnly (access_token y refresh_token).
- En desarrollo local:
  - sameSite: "lax"
  - secure: false
- En produccion cross-site HTTPS:
  - sameSite: "none"
  - secure: true

## 9. Integracion con API Gateway
El Gateway debe enrutar:
- /users/register -> users-service (ruta de registro)
- /users/login -> users-service
- /users/refresh -> users-service
- /users/logout -> users-service
- /users/me (GET) -> users-service
- /users/me (PATCH) -> users-service

Si hay rewrite de prefijo, confirmar que la ruta final coincida con la del users-service.

### Mapa ruta-permiso recomendado

- PATCH /users/me -> user_edit o user_edit_profile
- GET /users -> users_view
- PATCH /users/:id/permissions -> users_edit

Regla critica:

- Nunca permitir que el cliente mande sus propios permisos para autorizar una ruta.
- La autorizacion siempre debe consultar permisos reales en BD por userId autenticado.

### Sincronizacion segura con frontend

Despues de login:

1. Consumir `GET /users/me` para obtener perfil y `permissionCodes` canonicos.
2. Poblar servicio de permisos del frontend con esos `permissionCodes`.
3. Mantener directivas de UI (mostrar/ocultar botones) solo como UX.
4. Recordar que la autorizacion real vive en backend.

## 10. Checklist de verificacion rapida
1. POST /users/register crea usuario nuevo y responde 201.
2. Repetir mismo email retorna 409 con intOpCode 1001.
3. POST /users/login con el usuario nuevo responde 200.
4. Navegador recibe cookies en login.
5. Frontend no muestra status 0 en register/login.

## 11. Pruebas manuales sugeridas
### Registro exitoso
```bash
curl -i -X POST http://127.0.0.1:3000/users/register \
  -H "Content-Type: application/json" \
  -d '{"name":"Test User","email":"test.user@example.com","password":"Password123!"}'
```

### Registro duplicado
```bash
curl -i -X POST http://127.0.0.1:3000/users/register \
  -H "Content-Type: application/json" \
  -d '{"name":"Test User","email":"test.user@example.com","password":"Password123!"}'
```

### Login despues de registro
```bash
curl -i -X POST http://127.0.0.1:3000/users/login \
  -H "Content-Type: application/json" \
  -d '{"email":"test.user@example.com","password":"Password123!"}'
```
