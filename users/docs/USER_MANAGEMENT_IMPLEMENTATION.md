# User Management Implementation (Users Service + Angular Integration)

## 1. Backend DTO contracts

### POST /users request

```json
{
  "fullName": "Admin ERP",
  "email": "admin@erp.com",
  "password": "Admin123!",
  "phone": "+593999999999",
  "role": "admin",
  "department": "TI",
  "status": "active",
  "address": "Av. Central 123",
  "city": "Quito",
  "country": "Ecuador",
  "bio": "Administrador principal",
  "linkedin": "https://linkedin.com/in/admin",
  "github": "https://github.com/adminerp",
  "permissions": ["users_view", "users_edit", "ticket_view"]
}
```

### PATCH /users/:id and PATCH /users/me request

```json
{
  "fullName": "Admin ERP",
  "phone": "+593999999999",
  "role": "admin",
  "department": "TI",
  "status": "active",
  "address": "Av. Central 123",
  "city": "Quito",
  "country": "Ecuador",
  "bio": "Administrador principal",
  "linkedin": "https://linkedin.com/in/admin",
  "github": "https://github.com/adminerp"
}
```

### PATCH /users/:id/permissions request

```json
{
  "permissions": ["user_edit", "tickets_view", "ticket_view"]
}
```

### Enriched users response shape

```json
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": [
    {
      "userId": "uuid",
      "fullName": "Admin ERP",
      "email": "admin@erp.com",
      "role": "admin",
      "department": "TI",
      "phone": "+593999999999",
      "joinDate": "2026-04-11",
      "status": "active",
      "address": "Av. Central 123",
      "city": "Quito",
      "country": "Ecuador",
      "bio": "Administrador principal",
      "linkedin": "https://linkedin.com/in/admin",
      "github": "https://github.com/adminerp",
      "permissions": [
        {
          "id": "uuid",
          "code": "users_edit",
          "description": "Puede gestionar permisos de usuarios"
        }
      ]
    }
  ]
}
```

## 2. Implemented backend endpoints

- GET /users
- GET /users/:id
- PATCH /users/:id
- PATCH /users/:id/permissions
- POST /users
- Existing routes remain compatible:
  - GET/PATCH /users/me
  - login/refresh/logout with JWT cookies HttpOnly

## 3. SQL queries (exact)

### List users with enriched permissions

```sql
SELECT
    u.id::text,
    COALESCE(u.name, ''),
    COALESCE(uc.email, ''),
    COALESCE(u.role, ''),
    COALESCE(u.department, ''),
    COALESCE(u.phone, ''),
    COALESCE(u.join_date::text, ''),
    COALESCE(u.status, ''),
    COALESCE(u.address, ''),
    COALESCE(u.city, ''),
    COALESCE(u.country, ''),
    COALESCE(u.bio, ''),
    COALESCE(u.linkedin, ''),
    COALESCE(u.github, ''),
    COALESCE(
        jsonb_agg(
            DISTINCT jsonb_build_object(
                'id', p.id::text,
                'code', p.code,
                'description', COALESCE(p.description, '')
            )
        ) FILTER (WHERE p.id IS NOT NULL),
        '[]'::jsonb
    )
FROM users u
LEFT JOIN user_credentials uc ON uc.user_id = u.id
LEFT JOIN LATERAL unnest(COALESCE(u.permission_ids, '{}'::uuid[])) pid(permission_id) ON TRUE
LEFT JOIN permissions p ON p.id = pid.permission_id
GROUP BY
    u.id,
    u.name,
    uc.email,
    u.role,
    u.department,
    u.phone,
    u.join_date,
    u.status,
    u.address,
    u.city,
    u.country,
    u.bio,
    u.linkedin,
    u.github
ORDER BY u.name;
```

### Resolve permission codes and update users.permission_ids with CTE

```sql
WITH requested AS (
    SELECT unnest($2::text[]) AS code
),
normalized AS (
    SELECT lower(trim(code)) AS code
    FROM requested
),
resolved AS (
    SELECT n.code, p.id
    FROM normalized n
    LEFT JOIN permissions p ON p.code = n.code
),
missing AS (
    SELECT COALESCE(array_agg(code ORDER BY code), '{}'::text[]) AS missing_codes
    FROM resolved
    WHERE id IS NULL
),
updated AS (
    UPDATE users u
    SET permission_ids = (
        SELECT COALESCE(array_agg(id ORDER BY code), '{}'::uuid[])
        FROM resolved
        WHERE id IS NOT NULL
    )
    WHERE u.id = $1::uuid
      AND (SELECT cardinality(missing_codes) = 0 FROM missing)
    RETURNING u.id::text AS id
)
SELECT
    (SELECT missing_codes FROM missing) AS missing_codes,
    (SELECT id FROM updated LIMIT 1) AS updated_id;
```

## 4. Minimal Angular integration changes

No Angular source files were found in this workspace. Apply these changes in your frontend repository:

1. Replace mock user data source with API calls:
   - GET /users for grid
   - GET /users/:id for detail
   - PATCH /users/:id for profile edits
   - PATCH /users/:id/permissions for permission editor
2. Render enriched permissions directly from backend response:

```ts
permissionLabel(permission: { code: string; description: string }): string {
  return `${permission.code} - ${permission.description}`;
}
```

3. Preview strategy (2 items + N more):

```ts
const preview = user.permissions.slice(0, 2);
const remaining = Math.max(0, user.permissions.length - 2);
```

4. Keep withCredentials true in HttpClient requests to preserve JWT cookie auth.

5. Error handling for admin UI:
   - 422: show missing permissions or validation detail from data[0]
   - 403: no autorizado
   - 404: usuario no encontrado
   - 500: error interno

## 5. Test cases (payload examples)

### Success: PATCH /users/:id/permissions

```json
{
  "permissions": ["user_edit", "tickets_view", "ticket_view"]
}
```

Expected:
- HTTP 200
- intOpCode 0
- data[0].permissions with id/code/description

### Error: missing permission code

```json
{
  "permissions": ["user_edit", "permission_inexistente"]
}
```

Expected:
- HTTP 422
- intOpCode 1002
- data[0].missingPermissions contains permission_inexistente

### Error: forbidden self escalation

PATCH /users/:sameLoggedUserId/permissions

Expected:
- HTTP 403
- intOpCode 1004

### Error: invalid content type

PATCH with Content-Type != application/json

Expected:
- HTTP 400
- intOpCode 1002

## 6. Final security checklist

- Permissions are loaded from DB for authorization on every protected endpoint.
- Frontend permissions are used only for UI visibility.
- JWT is validated from HttpOnly cookie access_token.
- JWT validation includes signature, exp, iss, aud, jti.
- Revoked tokens are checked server-side (revocation list).
- Passwords are hashed (bcrypt) before storing in user_credentials.
- Permission changes by code are normalized and validated; unknown codes return 422.
- Self permission escalation is blocked.
- Permission management requires both permission check and privileged role (admin/moderador).
- API responses keep standard envelope: statusCode, intOpCode, data.
