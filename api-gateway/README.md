# API Gateway (Fastify)

Gateway HTTP para centralizar el acceso a microservicios del ERP.

## Requisitos

- Node.js 18+

## Configuracion

1. Copia `.env.example` a `.env`.
2. Ajusta las variables para tus servicios.

Variables principales:

- `APP_PORT`: puerto del gateway (default: `3000`)
- `APP_HOST`: host de escucha (default: `0.0.0.0`)
- `USERS_SERVICE_URL`: URL base del servicio Users
- `USERS_SERVICE_PREFIX`: prefijo publico del gateway para Users
- `USERS_SERVICE_REWRITE_PREFIX`: prefijo interno en Users
- `GROUPS_SERVICE_URL`: URL base del servicio Groups
- `GROUPS_SERVICE_PREFIX`: prefijo publico del gateway para Groups
- `GROUPS_SERVICE_REWRITE_PREFIX`: prefijo interno en Groups
- `TICKETS_SERVICE_URL`: URL base del servicio Tickets
- `TICKETS_SERVICE_PREFIX`: prefijo publico del gateway para Tickets
- `TICKETS_SERVICE_REWRITE_PREFIX`: prefijo interno en Tickets

## Ejecutar

```bash
npm install
npm run dev
```

## Endpoints del gateway

- `GET /health`
- `GET /services`

Proxy por defecto:

- `POST /users/register` -> `POST /api/v1/register` en Users
- `POST /users/add-user` -> `POST /api/v1/add-user` en Users
- `POST /users/login` -> `POST /api/v1/login` en Users
- `POST /users/forgot-password` -> `POST /api/v1/forgot-password` en Users
- `POST /users/reset-password` -> `POST /api/v1/reset-password` en Users
- `GET /users/me` -> `GET /api/v1/me` en Users
- `PATCH /users/me` -> `PATCH /api/v1/me` en Users
- `GET /users` -> `GET /api/v1/users` en Users
- `GET /users/:id` -> `GET /api/v1/users/:id` en Users
- `PATCH /users/:id` -> `PATCH /api/v1/users/:id` en Users
- `PATCH /users/:id/permissions` -> `PATCH /api/v1/users/:id/permissions` en Users
- `POST /users` -> `POST /api/v1/users` en Users

Mapa ruta-permiso (referencia, validado por users-service):

- `PATCH /users/me` -> `user_edit` o `user_edit_profile`
- `GET /users` -> `users_view`
- `PATCH /users/:id/permissions` -> `users_edit`

Nota de seguridad:

- El gateway no autoriza por si solo.
- La autorizacion real se evalua en backend contra permisos en base de datos.

Proxy Groups:

- `GET /groups` -> `GET /api/v1/groups` en Groups
- `GET /groups/:groupId` -> `GET /api/v1/groups/:groupId` en Groups
- `GET /groups/mine` -> `GET /api/v1/groups/mine` en Groups
- `POST /groups/create` -> `POST /api/v1/groups/create` en Groups
- `POST /groups/add-member` -> `POST /api/v1/groups/add-member` en Groups
- `PATCH /groups/:groupId` -> `PATCH /api/v1/groups/:groupId` en Groups
- `DELETE /groups/:groupId` -> `DELETE /api/v1/groups/:groupId` en Groups

Proxy Tickets:

- `GET /tickets` -> `GET /api/v1/tickets` en Tickets
- `GET /tickets/:ticketId` -> `GET /api/v1/tickets/:ticketId` en Tickets
- `GET /tickets/estado/:estado` -> `GET /api/v1/tickets/estado/:estado` en Tickets
- `POST /tickets/create` -> `POST /api/v1/tickets/create` en Tickets
- `PATCH /tickets/:ticketId/status` -> `PATCH /api/v1/tickets/:ticketId/status` en Tickets
- `POST /tickets/:ticketId/comments` -> `POST /api/v1/tickets/:ticketId/comments` en Tickets
- `POST /tickets/:ticketId/history` -> `POST /api/v1/tickets/:ticketId/history` en Tickets
- `DELETE /tickets/group/:groupId` -> `DELETE /api/v1/tickets/group/:groupId` en Tickets

## Agregar otros servicios

Usa `EXTRA_SERVICES_JSON` en `.env` con un arreglo JSON:

```json
[
  {
    "name": "products",
    "prefix": "/products",
    "upstream": "http://127.0.0.1:8081",
    "rewritePrefix": "/api/v1"
  }
]
```

Cada elemento crea automaticamente un nuevo proxy en el gateway.
