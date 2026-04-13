# Users Service (Go)

Servicio simple en Go con conexion a PostgreSQL y 3 endpoints:

- `POST /api/v1/register`
- `POST /api/v1/add-user`
- `POST /api/v1/login`

## 1. Requisitos

- Go 1.22+
- PostgreSQL

## 2. Variables de entorno

Edita los placeholders de `.env.example` con tus datos reales:

- `APP_PORT`
- `DB_HOST`
- `DB_PORT`
- `DB_USER`
- `DB_PASSWORD`
- `DB_NAME`
- `DB_SSLMODE`

Nota: este proyecto lee variables de entorno del sistema. Si quieres usar archivo `.env`, puedes cargarlo con tu herramienta preferida (por ejemplo, VS Code, direnv o script de shell).

## 3. Ejecutar el servicio

Desde la carpeta `users`:

```bash
go mod tidy
go run .
```

El servicio levanta por defecto en `http://127.0.0.1:8080`.

## 4. Flujo de datos

1. Cliente envia request JSON al endpoint.
2. El servicio valida campos obligatorios.
3. En `register` y `add-user`, el password se hashea con bcrypt antes de guardar.
4. El servicio persiste/consulta en PostgreSQL (tabla `users`).
5. El servicio responde con envelope uniforme:

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": []
}
```

## 5. Endpoints

### Register

`POST /api/v1/register`

Request:

```json
{
  "name": "Juan Perez",
  "email": "juan@example.com",
  "password": "123456"
}
```

### AddUser

`POST /api/v1/add-user`

Request:

```json
{
  "name": "Admin Uno",
  "email": "admin@example.com",
  "password": "123456",
  "role": "admin"
}
```

### Login

`POST /api/v1/login`

Request:

```json
{
  "email": "juan@example.com",
  "password": "123456"
}
```

Response esperada:

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": [
    {
      "token": "XXXX.XXXXX.XXXXX",
      "message": "Login exitoso"
    }
  ]
}
```

## 6. JSON Schema del login

Se incluye en:

- `docs/login-response.schema.json`

## 7. Estructura DB (auto-creada)

Al iniciar, el servicio crea esta tabla si no existe:

- `users(id, name, email, password_hash, role, created_at)`

## 8. Como implementar JWT despues

JWT aun NO esta implementado (hoy se devuelve un placeholder).

Pasos recomendados para que lo implementes:

1. Instala libreria JWT:

```bash
go get github.com/golang-jwt/jwt/v5
```

2. Crea una funcion `generateJWT(userID, email, role)` que:
- arme claims (`sub`, `email`, `role`, `exp`, `iat`)
- firme con `JWT_SECRET`

3. En `handleLogin`, reemplaza:
- token placeholder `"XXXX.XXXXX.XXXXX"`
- por token real firmado

4. Crea middleware `authMiddleware` que:
- lea header `Authorization: Bearer <token>`
- valide firma y expiracion
- coloque claims en `context.Context`

5. Protege endpoints sensibles (por ejemplo `add-user`) con ese middleware.

6. Opcional recomendado:
- refresh token
- blacklist/rotacion
- revocacion por cambio de password
# Users Service (Go)

Servicio HTTP simple en Go para gestionar autenticacion y altas de usuario, conectado a base de datos mediante funciones SQL sencillas.

## Que hace este servicio

Este servicio expone 3 endpoints:

- Login
- Register
- AddUser

Cada endpoint recibe JSON, ejecuta una consulta a base de datos y responde con un formato unificado:

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": []
}
```

## Flujo general

1. La aplicacion carga configuracion desde variables de entorno.
2. Se conecta a la base de datos (PostgreSQL o MySQL segun DB_DRIVER).
3. Levanta el servidor HTTP (por defecto en :8080).
4. Cuando llega una peticion:
   - Decodifica el JSON de entrada.
   - Ejecuta la funcion SQL correspondiente.
   - Devuelve una respuesta JSON estandar.

## Estructura del proyecto

- main.go: arranque del servicio, rutas y servidor HTTP.
- internal/config/config.go: lectura de variables de entorno.
- internal/database/database.go: creacion de conexion a BD y DSN.
- internal/models/models.go: modelos de request/response.
- internal/handlers/handlers.go: logica de Login, Register y AddUser.
- .env.example: placeholders para configurar entorno.

## Variables de entorno

Usa el archivo .env.example como guia:

```env
SERVER_PORT=:8080

# Elige: postgres o mysql
DB_DRIVER=postgres

DB_HOST=YOUR_DB_HOST
DB_PORT=5432
DB_USER=YOUR_DB_USER
DB_PASSWORD=YOUR_DB_PASSWORD
DB_NAME=YOUR_DB_NAME
```

## Endpoints

Base URL local: http://127.0.0.1:8080

### 1) Login

Ruta: POST /login

Body:

```json
{
  "username": "admin",
  "password": "123456"
}
```

Consulta usada:

- login(username, password)

Implementacion actual en SQL desde Go:

```sql
SELECT token, message FROM login($1, $2)
```

Respuesta esperada (ejemplo):

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": [
    {
      "token": "XXXX.XXXXX.XXXXX",
      "message": "Login exitoso"
    }
  ]
}
```

### 2) Register

Ruta: POST /register

Body:

```json
{
  "username": "nuevo_usuario",
  "password": "123456",
  "email": "correo@ejemplo.com"
}
```

Consulta usada:

- register(username, password, email)

Implementacion actual en SQL desde Go:

```sql
SELECT message FROM register($1, $2, $3)
```

### 3) AddUser

Ruta: POST /add-user

Body:

```json
{
  "username": "usuario_interno",
  "email": "interno@ejemplo.com",
  "role": "admin"
}
```

Consulta usada:

- add_user(username, email, role)

Implementacion actual en SQL desde Go:

```sql
SELECT message FROM add_user($1, $2, $3)
```

## Ejecutar el servicio

1. Configura variables de entorno con tus datos reales de BD.
2. Descarga dependencias:

```bash
go mod tidy
```

3. Ejecuta:

```bash
go run .
```

Si todo esta bien, veras un log similar a:

- Users service running on :8080

## Ejemplos rapidos con curl

### Login

```bash
curl -X POST http://127.0.0.1:8080/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"123456"}'
```

### Register

```bash
curl -X POST http://127.0.0.1:8080/register \
  -H "Content-Type: application/json" \
  -d '{"username":"nuevo","password":"123456","email":"nuevo@mail.com"}'
```

### AddUser

```bash
curl -X POST http://127.0.0.1:8080/add-user \
  -H "Content-Type: application/json" \
  -d '{"username":"interno","email":"interno@mail.com","role":"admin"}'
```

## JWT (aun no implementado)

Actualmente el servicio no genera ni valida JWT. Para implementarlo luego:

1. Instala una libreria JWT (por ejemplo github.com/golang-jwt/jwt/v5).
2. Agrega JWT_SECRET en variables de entorno.
3. En Login, una vez validadas credenciales en BD, genera un token firmado.
4. Incluye claims como sub, iat y exp.
5. Devuelve ese token en data[0].token.
6. Crea middleware para validar Authorization: Bearer <token>.
7. Protege endpoints internos (por ejemplo AddUser).

## Notas

- El servicio usa placeholders para que conectes tu propia base de datos.
- Si cambian firmas o columnas de tus funciones SQL, ajusta los Scan en los handlers.
- Si usas MySQL, define DB_DRIVER=mysql y configura su puerto (normalmente 3306).
