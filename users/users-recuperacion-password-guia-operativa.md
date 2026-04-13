# Guia Operativa: Recuperacion de contrasena por correo (users-service)

Este documento define exactamente que debes implementar en el microservicio de users para soportar el flujo frontend:
- `POST /users/forgot-password`
- `POST /users/reset-password`

## 1) Contrato de endpoints

### 1.1 POST /users/forgot-password
Request:

```json
{
  "email": "usuario@dominio.com",
  "resetUrlBase": "http://localhost:4200/auth/reset-password"
}
```

Response (siempre 200 para evitar enumeracion de usuarios):

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": [
    {
      "message": "Si el correo existe, se envio un enlace de recuperacion."
    }
  ]
}
```

### 1.2 POST /users/reset-password
Request:

```json
{
  "token": "<token>",
  "newPassword": "NuevaPassword123!",
  "confirmPassword": "NuevaPassword123!",
  "email": "usuario@dominio.com"
}
```

Response:

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": [
    {
      "message": "Contrasena actualizada correctamente"
    }
  ]
}
```

## 2) Cambios obligatorios en autenticacion existente

Tu `fn_login` actual compara password plano. Debes usar `crypt` para hash bcrypt:

```sql
CREATE OR REPLACE FUNCTION fn_login(p_email TEXT, p_password TEXT)
RETURNS TABLE (
    id UUID,
    name TEXT,
    email TEXT,
    role TEXT,
    department TEXT,
    status TEXT,
    permission_ids UUID[],
    permission_codes TEXT[]
)
LANGUAGE sql
AS $$
    SELECT
        u.id,
        u.name,
        uc.email,
        u.role,
        u.department,
        u.status,
        u.permission_ids,
        ARRAY(
            SELECT p.code
            FROM permissions p
            WHERE p.id = ANY(u.permission_ids)
            ORDER BY p.id
        )
    FROM user_credentials uc
    JOIN users u ON u.id = uc.user_id
    WHERE lower(trim(uc.email)) = lower(trim(p_email))
      AND uc.password = crypt(p_password, uc.password);
$$;
```

Y en registro/creacion, guardar hash:

```sql
INSERT INTO user_credentials (user_id, email, password)
VALUES (v_user_id, lower(trim(p_email)), crypt(p_password, gen_salt('bf')));
```

## 3) Persistencia para reset token

Crea una tabla de recuperacion:

```sql
CREATE TABLE password_reset_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_password_reset_tokens_user_id ON password_reset_tokens(user_id);
CREATE INDEX idx_password_reset_tokens_expires_at ON password_reset_tokens(expires_at);
```

## 4) Flujo backend detallado

### 4.1 forgot-password
1. Normalizar email (`lower(trim(email))`).
2. Buscar `user_id` en `user_credentials`.
3. Responder siempre 200 generico (aunque no exista).
4. Si existe usuario:
   - Generar token aleatorio fuerte (32 bytes).
   - Guardar solo hash del token: `crypt(token, gen_salt('bf'))`.
   - Expiracion recomendada: 15 minutos.
   - Guardar en `password_reset_tokens`.
   - Construir URL: `${resetUrlBase}?token=${token}&email=${email}`.
   - Enviar correo usando plantilla de [docs/microservicios/users-password-recovery-email-template.html](docs/microservicios/users-password-recovery-email-template.html).

### 4.2 reset-password
1. Validar `newPassword` y `confirmPassword` (coincidencia y politica fuerte).
2. Buscar token activo (`used_at IS NULL` y `expires_at > NOW()`).
3. Verificar token plano contra hash guardado (`token_hash = crypt(tokenPlano, token_hash)`).
4. Si valido:
   - Actualizar password del usuario en `user_credentials` con bcrypt.
   - Marcar token como usado (`used_at = NOW()`).
   - Invalidar otros tokens activos del mismo usuario (recomendado).
5. Responder 200.

## 5) Politica minima de password (backend)

- Minimo 10 caracteres
- Al menos 1 mayuscula
- Al menos 1 minuscula
- Al menos 1 numero
- Al menos 1 simbolo especial `@#$%&*!`
- Rechazar si es igual a la actual

## 6) Seguridad recomendada

- Rate-limit en `/forgot-password` (por IP y por email).
- Auditoria: registrar evento de solicitud y de cambio exitoso.
- No revelar si el email existe.
- No guardar tokens de reset en texto plano.
- Expiracion corta (10-20 min).

## 7) Integracion con frontend de este repo

Ya queda esperando exactamente estos endpoints:
- `POST /users/forgot-password`
- `POST /users/reset-password`

Y envia:
- `email`
- `resetUrlBase` (en forgot)
- `token`, `newPassword`, `confirmPassword`, `email` opcional (en reset)

## 8) Ejemplo de envio de correo (pseudo Node)

```ts
const html = template
  .replaceAll('{{appName}}', 'Sistema ERP')
  .replaceAll('{{fullName}}', user.name)
  .replaceAll('{{resetUrl}}', resetUrl)
  .replaceAll('{{expiresMinutes}}', '15');

await mailer.sendMail({
  to: user.email,
  subject: 'Recuperacion de contrasena',
  html
});
```
