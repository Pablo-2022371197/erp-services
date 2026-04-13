# Instrucciones: funcionalidad completa de Tickets

Este documento resume lo necesario para tener el modulo de tickets completo en el ERP, usando microservicios via API Gateway.

## 1) Requisitos de entorno

1. Levantar microservicios:
- users en puerto 8080
- groups en puerto 8081
- tickets en puerto 8082
- api-gateway en puerto 3000

2. Verificar health del gateway:
- GET http://127.0.0.1:3000/health

3. Frontend:
- API base apuntando al gateway (3000)
- Requests con withCredentials habilitado

## 2) Endpoints de tickets esperados

Base path por gateway: /tickets

Obligatorios para flujo actual frontend:
1. GET /tickets
2. GET /tickets/:ticketId
3. GET /tickets/estado/:estado
4. POST /tickets/create
5. PATCH /tickets/:ticketId/status
6. POST /tickets/:ticketId/comments
7. POST /tickets/:ticketId/history

Recomendados para modulo 100% completo:
1. DELETE /tickets/:ticketId
2. PATCH /tickets/:ticketId (edicion total de titulo, descripcion, prioridad, asignado, fecha limite)
3. GET /tickets/group/:groupId (o query param groupId) para filtrar server-side

## 3) Contratos de payload

### 3.1 Crear ticket
POST /tickets/create

Body:
{
  "group_nombre": "Equipo Azul",
  "titulo": "Error en login",
  "descripcion": "No permite iniciar sesion",
  "estado": "abierto",
  "asignado_a": "juan@empresa.com",
  "prioridad": "alta",
  "fecha_limite": "2026-05-01T18:00:00Z"
}

### 3.2 Actualizar estado
PATCH /tickets/:ticketId/status

Body:
{
  "nuevo_estado": "en_progreso",
  "autor": "maria@empresa.com"
}

### 3.3 Agregar comentario
POST /tickets/:ticketId/comments

Body:
{
  "autor": "maria@empresa.com",
  "texto": "Se inicio analisis",
  "fecha": "2026-04-09T12:00:00Z"
}

### 3.4 Agregar historial
POST /tickets/:ticketId/history

Body:
{
  "campo": "prioridad",
  "valor_anterior": "media",
  "valor_nuevo": "alta",
  "autor": "maria@empresa.com",
  "fecha": "2026-04-09T12:00:00Z"
}

## 4) Permisos recomendados

Para alinear backend y frontend, usar codigos consistentes (formato underscore):

1. tickets_view o ticket_view: ver listado/detalle
2. tickets_add o ticket_add: crear ticket
3. tickets_edit o ticket_edit: editar ticket
4. ticket_edit_state: mover estado en tablero Kanban
5. ticket_delete: eliminar ticket
6. admin/role admin: bypass controlado

## 5) SQL requerido (tickets)

Validar que existan estas funciones:
1. fn_create_ticket(text,text,text,text,text,text,timestamptz)
2. fn_get_ticket_by_id(uuid)
3. fn_get_all_tickets()
4. fn_get_tickets_by_estado(text)
5. fn_update_ticket_status(uuid,text,text)
6. fn_add_ticket_comment(uuid,text,text,timestamptz)
7. fn_add_ticket_history(uuid,text,text,text,text,timestamptz)
8. fn_delete_tickets_by_group_id(uuid)

## 6) Estado actual del frontend

Ya implementado en frontend:
1. TicketService conectado al gateway (sin mocks/localStorage)
2. Mapeo de estados/prioridades backend -> UI
3. Creacion, cambio de estado, comentarios e historial via endpoints de microservicio
4. Filtro por grupo desde dashboard
5. Loader en tabla de tickets del dashboard (vista lista)

## 7) Pendientes para completitud total

1. Implementar DELETE /tickets/:ticketId en backend para eliminacion individual
2. Implementar PATCH /tickets/:ticketId para edicion completa
3. (Opcional) Implementar GET por groupId en backend para mejorar performance
4. Estandarizar permisos entre backend y frontend sin aliases ambiguos
5. Agregar pruebas de integracion de tickets en gateway

## 8) Checklist de prueba rapida

1. Login exitoso (cookie/tokens validos)
2. GET /tickets retorna datos
3. Crear ticket desde dashboard
4. Editar estado por Kanban
5. Agregar comentario desde detalle
6. Agregar historial desde flujo de cambios
7. Filtrar por grupo y prioridad
8. Ver loader en tabla mientras carga datos

## 9) Manejo de errores sugerido

Mapeo minimo recomendado:
1. 401: sesion expirada o token invalido
2. 403: permisos insuficientes
3. 404: ticket no encontrado
4. 422: payload invalido
5. 500: error interno

Mantener envelope uniforme:
{
  "statusCode": 200,
  "intOpCode": 0,
  "data": []
}
