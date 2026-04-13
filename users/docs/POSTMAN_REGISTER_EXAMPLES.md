# Postman: Casos para POST /users/register

Base URL sugerida (Gateway):

- http://127.0.0.1:3000

Ruta:

- POST /users/register

Headers:

- Content-Type: application/json

## 1. Caso exitoso

Body (raw JSON):

```json
{
  "username": "jperez",
  "fullName": "Juan Perez",
  "email": "juan.perez@example.com",
  "birthDate": "1998-08-12",
  "phone": "+593987654321",
  "address": "Av. Siempre Viva 123",
  "password": "Password123!",
  "confirmPassword": "Password123!",
  "acceptTerms": true,
  "role": "Usuario",
  "department": "Tecnologia",
  "city": "Quito",
  "country": "Ecuador",
  "bio": "Backend engineer",
  "linkedin": "https://linkedin.com/in/jperez",
  "github": "https://github.com/jperez"
}
```

Esperado:

- HTTP 201
- intOpCode 0
- data[0].userId con UUID

## 2. Caso email duplicado

Body (raw JSON):

```json
{
  "username": "jperez2",
  "fullName": "Juan Perez 2",
  "email": "juan.perez@example.com",
  "password": "Password123!",
  "confirmPassword": "Password123!",
  "acceptTerms": true
}
```

Esperado:

- HTTP 409
- intOpCode 1001
- message: El email ya se encuentra registrado

## 3. Caso JSON inválido

Body mal formado (raw JSON):

```json
{
  "username": "jperez",
  "email": "juan.perez@example.com",
  "password": "Password123!",
  "confirmPassword": "Password123!",
  "acceptTerms": true,
}
```

Esperado:

- HTTP 422
- intOpCode 1003
- message: JSON invalido

## 4. Caso validación fallida

Body (raw JSON):

```json
{
  "username": "jp",
  "email": "no-es-email",
  "password": "123",
  "confirmPassword": "1234",
  "acceptTerms": false
}
```

Esperado:

- HTTP 400
- intOpCode 1002
- message con detalle de regla incumplida
