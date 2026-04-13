package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"groups/internal/config"
	"groups/internal/httpx"
	"groups/internal/middleware"
)

type Handler struct {
	db  *sql.DB
	cfg config.Config
}

type createGroupRequest struct {
	Nombre            string          `json:"nombre"`
	Nivel             string          `json:"nivel"`
	Autor             string          `json:"autor"`
	Integrantes       int             `json:"integrantes"`
	Tickets           int             `json:"tickets"`
	Descripcion       string          `json:"descripcion"`
	MemberIDs         []string        `json:"member_ids"`
	SelectedMemberIDs []string        `json:"selected_member_ids"`
	Miembros          json.RawMessage `json:"miembros"`
	Members           json.RawMessage `json:"members"`
	SelectedMembers   json.RawMessage `json:"selectedMembers"`
}

type createGroupMemberPayload struct {
	UserID       string `json:"user_id"`
	ID           string `json:"id"`
	UserIDLegacy string `json:"userId"`
}

type addGroupMemberRequest struct {
	GroupID           string `json:"group_id"`
	UserID            string `json:"user_id"`
	GroupNombre       string `json:"group_nombre"`
	UserName          string `json:"user_name"`
	LegacyGroupNombre string `json:"groupNombre"`
	LegacyUserName    string `json:"userName"`
}

type updateGroupRequest struct {
	Nombre      *string          `json:"nombre"`
	Nivel       *string          `json:"nivel"`
	Autor       *string          `json:"autor"`
	Descripcion *string          `json:"descripcion"`
	Integrantes *json.RawMessage `json:"integrantes"`
	Tickets     *json.RawMessage `json:"tickets"`
	Miembros    *json.RawMessage `json:"miembros"`
}

type groupWithMembers struct {
	ID          string          `json:"id"`
	Nombre      string          `json:"nombre"`
	Nivel       string          `json:"nivel"`
	Autor       string          `json:"autor"`
	Integrantes int             `json:"integrantes"`
	Tickets     int             `json:"tickets"`
	Descripcion string          `json:"descripcion"`
	Miembros    json.RawMessage `json:"miembros"`
}

type groupMetadata struct {
	ID          string `json:"id"`
	Nombre      string `json:"nombre"`
	Nivel       string `json:"nivel"`
	Autor       string `json:"autor"`
	Integrantes int    `json:"integrantes"`
	Tickets     int    `json:"tickets"`
	Descripcion string `json:"descripcion"`
}

var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func New(db *sql.DB, cfg config.Config) *Handler {
	return &Handler{db: db, cfg: cfg}
}

func (h *Handler) HandleCreateGroup(w http.ResponseWriter, r *http.Request) {
	var req createGroupRequest
	if err := httpx.DecodeBody(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, 6001, []map[string]string{{"message": "JSON invalido"}})
		return
	}

	if strings.TrimSpace(req.Nombre) == "" || strings.TrimSpace(req.Nivel) == "" || strings.TrimSpace(req.Autor) == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, 6002, []map[string]string{{"message": "nombre, nivel y autor son obligatorios"}})
		return
	}

	memberIDs, err := extractCreateMemberIDs(req)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, 6002, []map[string]string{{"message": err.Error()}})
		return
	}

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6003, []map[string]string{{"message": "no se pudo iniciar la transaccion"}})
		return
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var groupID string
	err = tx.QueryRow(
		`SELECT fn_create_group_v2($1, $2, $3, $4)`,
		strings.TrimSpace(req.Nombre),
		strings.TrimSpace(req.Nivel),
		strings.TrimSpace(req.Autor),
		strings.TrimSpace(req.Descripcion),
	).Scan(&groupID)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6003, []map[string]string{{"message": "no se pudo crear el grupo"}})
		return
	}

	addedMembers := 0
	for _, memberID := range memberIDs {
		var inserted bool
		err = tx.QueryRow(
			`SELECT fn_add_group_member_by_ids($1::uuid, $2::uuid)`,
			groupID,
			memberID,
		).Scan(&inserted)
		if err != nil {
			errText := strings.ToLower(err.Error())
			if strings.Contains(errText, "user_not_found") {
				httpx.WriteJSON(w, http.StatusBadRequest, 6106, []map[string]string{{"message": "uno o mas usuarios seleccionados no existen"}})
				return
			}
			httpx.WriteJSON(w, http.StatusInternalServerError, 6003, []map[string]string{{"message": "no se pudieron asociar los miembros al grupo"}})
			return
		}

		if inserted {
			addedMembers++
		}
	}

	if err := syncGroupIntegrantesTx(tx, groupID); err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6003, []map[string]string{{"message": "no se pudo actualizar la cantidad de integrantes"}})
		return
	}

	if err := tx.Commit(); err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6003, []map[string]string{{"message": "no se pudo confirmar la creacion del grupo"}})
		return
	}
	committed = true

	httpx.WriteJSON(w, http.StatusCreated, 0, []map[string]any{{"message": "Grupo creado", "id": groupID, "miembros_agregados": addedMembers}})
}

func (h *Handler) HandleAddGroupMember(w http.ResponseWriter, r *http.Request) {
	var req addGroupMemberRequest
	if err := httpx.DecodeBody(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, 6101, []map[string]string{{"message": "JSON invalido"}})
		return
	}

	groupID := strings.TrimSpace(req.GroupID)
	userID := strings.TrimSpace(req.UserID)

	groupNombre := strings.TrimSpace(req.GroupNombre)
	if groupNombre == "" {
		groupNombre = strings.TrimSpace(req.LegacyGroupNombre)
	}

	userName := strings.TrimSpace(req.UserName)
	if userName == "" {
		userName = strings.TrimSpace(req.LegacyUserName)
	}

	useIDs := groupID != "" || userID != ""
	if useIDs && (groupID == "" || userID == "") {
		httpx.WriteJSON(w, http.StatusBadRequest, 6102, []map[string]string{{"message": "debes enviar group_id y user_id juntos"}})
		return
	}

	if !useIDs && (groupNombre == "" || userName == "") {
		httpx.WriteJSON(w, http.StatusBadRequest, 6102, []map[string]string{{"message": "debes enviar group_id/user_id o group_nombre/user_name"}})
		return
	}

	var inserted bool
	var err error
	if useIDs {
		err = h.db.QueryRow(
			`SELECT fn_add_group_member_by_ids($1::uuid, $2::uuid)`,
			groupID,
			userID,
		).Scan(&inserted)
	} else {
		err = h.db.QueryRow(
			`SELECT fn_add_group_member($1, $2)`,
			groupNombre,
			userName,
		).Scan(&inserted)
	}

	if err != nil {
		handleAddMemberError(w, err)
		return
	}

	resolvedGroupID := groupID
	if !useIDs {
		resolvedGroupID, err = resolveGroupIDByName(h.db, groupNombre)
		if err != nil {
			httpx.WriteJSON(w, http.StatusInternalServerError, 6103, []map[string]string{{"message": "no se pudo sincronizar el grupo"}})
			return
		}
	}

	if err := syncGroupIntegrantes(h.db, resolvedGroupID); err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6103, []map[string]string{{"message": "no se pudo actualizar la cantidad de integrantes"}})
		return
	}

	if !inserted {
		httpx.WriteJSON(w, http.StatusOK, 6104, []map[string]string{{"message": "El usuario ya pertenece al grupo"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, 0, []map[string]string{{"message": "Miembro agregado"}})
}

func (h *Handler) HandleUpdateGroup(w http.ResponseWriter, r *http.Request) {
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	if !uuidPattern.MatchString(groupID) {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, 6102, []map[string]string{{"message": "groupId debe ser un UUID valido"}})
		return
	}

	var req updateGroupRequest
	if err := httpx.DecodeBody(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, 6102, []map[string]string{{"message": "payload invalido"}})
		return
	}

	if req.Integrantes != nil || req.Tickets != nil || req.Miembros != nil {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, 6102, []map[string]string{{"message": "integrantes, tickets y miembros no se pueden modificar en este endpoint"}})
		return
	}

	hasAllowedField := req.Nombre != nil || req.Nivel != nil || req.Autor != nil || req.Descripcion != nil
	if !hasAllowedField {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, 6102, []map[string]string{{"message": "debes enviar al menos un campo para actualizar"}})
		return
	}

	var nombreArg any
	if req.Nombre != nil {
		nombre := strings.TrimSpace(*req.Nombre)
		if len(nombre) < 3 || len(nombre) > 120 {
			httpx.WriteJSON(w, http.StatusUnprocessableEntity, 6102, []map[string]string{{"message": "nombre debe tener entre 3 y 120 caracteres"}})
			return
		}
		nombreArg = nombre
	}

	var nivelArg any
	if req.Nivel != nil {
		nivel, ok := normalizeNivel(*req.Nivel)
		if !ok {
			httpx.WriteJSON(w, http.StatusUnprocessableEntity, 6102, []map[string]string{{"message": "nivel debe ser Basico, Intermedio o Avanzado"}})
			return
		}
		nivelArg = nivel
	}

	var autorArg any
	if req.Autor != nil {
		autor := strings.TrimSpace(*req.Autor)
		if len(autor) < 3 || len(autor) > 120 {
			httpx.WriteJSON(w, http.StatusUnprocessableEntity, 6102, []map[string]string{{"message": "autor debe tener entre 3 y 120 caracteres"}})
			return
		}
		autorArg = autor
	}

	var descripcionArg any
	if req.Descripcion != nil {
		descripcion := strings.TrimSpace(*req.Descripcion)
		if len(descripcion) > 1000 {
			httpx.WriteJSON(w, http.StatusUnprocessableEntity, 6102, []map[string]string{{"message": "descripcion no puede exceder 1000 caracteres"}})
			return
		}
		descripcionArg = descripcion
	}

	var exists bool
	if err := h.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM groups WHERE id = $1::uuid)`, groupID).Scan(&exists); err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6199, []map[string]string{{"message": "error interno al validar grupo"}})
		return
	}
	if !exists {
		httpx.WriteJSON(w, http.StatusNotFound, 6104, []map[string]string{{"message": "grupo no encontrado"}})
		return
	}

	var updated groupMetadata
	err := h.db.QueryRow(
		`SELECT id::text, nombre, nivel, autor, integrantes, tickets, descripcion
		 FROM fn_update_group($1::uuid, $2, $3, $4, $5)`,
		groupID,
		nombreArg,
		nivelArg,
		autorArg,
		descripcionArg,
	).Scan(
		&updated.ID,
		&updated.Nombre,
		&updated.Nivel,
		&updated.Autor,
		&updated.Integrantes,
		&updated.Tickets,
		&updated.Descripcion,
	)
	if err != nil {
		errText := strings.ToLower(err.Error())
		if err == sql.ErrNoRows {
			httpx.WriteJSON(w, http.StatusNotFound, 6104, []map[string]string{{"message": "grupo no encontrado"}})
			return
		}
		if strings.Contains(errText, "group_name_exists") || strings.Contains(errText, "duplicate key value") {
			httpx.WriteJSON(w, http.StatusUnprocessableEntity, 6102, []map[string]string{{"message": "el nombre del grupo ya existe"}})
			return
		}

		httpx.WriteJSON(w, http.StatusInternalServerError, 6199, []map[string]string{{"message": "error interno actualizando el grupo"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, 2100, []groupMetadata{updated})
}

func (h *Handler) HandleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	if !uuidPattern.MatchString(groupID) {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, 6102, []map[string]string{{"message": "groupId debe ser un UUID valido"}})
		return
	}

	var deleted bool
	err := h.db.QueryRow(`SELECT fn_delete_group($1::uuid)`, groupID).Scan(&deleted)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6199, []map[string]string{{"message": "error interno eliminando el grupo"}})
		return
	}

	if !deleted {
		httpx.WriteJSON(w, http.StatusNotFound, 6104, []map[string]string{{"message": "grupo no encontrado"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, 2200, []map[string]string{{"message": "Grupo eliminado", "id": groupID}})
}

func (h *Handler) HandleGetGroupsWithMembers(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(`
		SELECT
			id::text,
			nombre,
			nivel,
			autor,
			integrantes,
			tickets,
			descripcion,
			miembros::text
		FROM fn_get_groups_with_members()
	`)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6201, []map[string]string{{"message": "no se pudieron obtener los grupos"}})
		return
	}
	defer rows.Close()

	groups, err := scanGroupRows(rows)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6202, []map[string]string{{"message": "error procesando resultados"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, 0, groups)
}

func (h *Handler) HandleGetGroupByID(w http.ResponseWriter, r *http.Request) {
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	if !uuidPattern.MatchString(groupID) {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, 6102, []map[string]string{{"message": "groupId debe ser un UUID valido"}})
		return
	}

	rows, err := h.db.Query(`
		SELECT
			id::text,
			nombre,
			nivel,
			autor,
			integrantes,
			tickets,
			descripcion,
			miembros::text
		FROM fn_get_group_with_members_by_id($1::uuid)
	`, groupID)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6207, []map[string]string{{"message": "no se pudo obtener el grupo"}})
		return
	}
	defer rows.Close()

	groups, err := scanGroupRows(rows)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6208, []map[string]string{{"message": "error procesando resultados"}})
		return
	}

	if len(groups) == 0 {
		httpx.WriteJSON(w, http.StatusNotFound, 6104, []map[string]string{{"message": "grupo no encontrado"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, 0, groups[0])
}

func (h *Handler) HandleGetMyGroups(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetClaimsFromContext(r.Context())
	if !ok {
		httpx.WriteJSON(w, http.StatusUnauthorized, 6204, []map[string]string{{"message": "usuario no autenticado"}})
		return
	}

	userID := strings.TrimSpace(claims.UserID)
	if userID == "" {
		userID = strings.TrimSpace(claims.Subject)
	}

	if userID == "" {
		httpx.WriteJSON(w, http.StatusUnauthorized, 6204, []map[string]string{{"message": "token sin user_id"}})
		return
	}

	rows, err := h.db.Query(`
		SELECT
			id::text,
			nombre,
			nivel,
			autor,
			integrantes,
			tickets,
			descripcion,
			miembros::text
		FROM fn_get_groups_with_members_by_user_id($1::uuid)
	`, userID)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6205, []map[string]string{{"message": "no se pudieron obtener tus grupos"}})
		return
	}
	defer rows.Close()

	groups, err := scanGroupRows(rows)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, 6206, []map[string]string{{"message": "error procesando resultados"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, 0, groups)
}

func scanGroupRows(rows *sql.Rows) ([]groupWithMembers, error) {
	groups := make([]groupWithMembers, 0)
	for rows.Next() {
		var item groupWithMembers
		var membersJSON string

		if err := rows.Scan(
			&item.ID,
			&item.Nombre,
			&item.Nivel,
			&item.Autor,
			&item.Integrantes,
			&item.Tickets,
			&item.Descripcion,
			&membersJSON,
		); err != nil {
			return nil, err
		}

		if strings.TrimSpace(membersJSON) == "" {
			membersJSON = "[]"
		}
		item.Miembros = json.RawMessage(membersJSON)
		groups = append(groups, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return groups, nil
}

func handleAddMemberError(w http.ResponseWriter, err error) {
	errText := strings.ToLower(err.Error())

	if strings.Contains(errText, "group_not_found") {
		httpx.WriteJSON(w, http.StatusNotFound, 6105, []map[string]string{{"message": "grupo no encontrado"}})
		return
	}

	if strings.Contains(errText, "user_not_found") {
		httpx.WriteJSON(w, http.StatusNotFound, 6106, []map[string]string{{"message": "usuario no encontrado"}})
		return
	}

	if strings.Contains(errText, "invalid input syntax for type uuid") {
		httpx.WriteJSON(w, http.StatusBadRequest, 6107, []map[string]string{{"message": "group_id o user_id no tienen formato UUID valido"}})
		return
	}

	httpx.WriteJSON(w, http.StatusInternalServerError, 6103, []map[string]string{{"message": "no se pudo agregar el miembro al grupo"}})
}

func normalizeNivel(raw string) (string, bool) {
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "basico":
		return "Basico", true
	case "intermedio":
		return "Intermedio", true
	case "avanzado":
		return "Avanzado", true
	default:
		return "", false
	}
}

func extractCreateMemberIDs(req createGroupRequest) ([]string, error) {
	ids := make([]string, 0)
	seen := make(map[string]struct{})

	for _, rawID := range req.MemberIDs {
		if err := appendUniqueUUID(seen, rawID, &ids); err != nil {
			return nil, err
		}
	}

	for _, rawID := range req.SelectedMemberIDs {
		if err := appendUniqueUUID(seen, rawID, &ids); err != nil {
			return nil, err
		}
	}

	for _, rawPayload := range []json.RawMessage{req.Miembros, req.Members, req.SelectedMembers} {
		if len(rawPayload) == 0 || strings.EqualFold(strings.TrimSpace(string(rawPayload)), "null") {
			continue
		}

		var rawIDs []string
		if err := json.Unmarshal(rawPayload, &rawIDs); err == nil {
			for _, rawID := range rawIDs {
				if err := appendUniqueUUID(seen, rawID, &ids); err != nil {
					return nil, err
				}
			}
			continue
		}

		var objects []createGroupMemberPayload
		if err := json.Unmarshal(rawPayload, &objects); err == nil {
			for _, item := range objects {
				candidate := strings.TrimSpace(item.UserID)
				if candidate == "" {
					candidate = strings.TrimSpace(item.ID)
				}
				if candidate == "" {
					candidate = strings.TrimSpace(item.UserIDLegacy)
				}
				if candidate == "" {
					continue
				}
				if err := appendUniqueUUID(seen, candidate, &ids); err != nil {
					return nil, err
				}
			}
			continue
		}

		return nil, &validationError{message: "formato invalido en miembros seleccionados"}
	}

	return ids, nil
}

func appendUniqueUUID(seen map[string]struct{}, rawID string, out *[]string) error {
	id := strings.TrimSpace(rawID)
	if id == "" {
		return nil
	}
	if !uuidPattern.MatchString(id) {
		return &validationError{message: "todos los IDs de miembros deben ser UUID validos"}
	}
	normalized := strings.ToLower(id)
	if _, ok := seen[normalized]; ok {
		return nil
	}
	seen[normalized] = struct{}{}
	*out = append(*out, id)
	return nil
}

func syncGroupIntegrantes(db *sql.DB, groupID string) error {
	_, err := db.Exec(
		`UPDATE groups
		 SET integrantes = (
			SELECT COUNT(*)
			FROM group_members gm
			WHERE gm.group_id = $1::uuid
		)
		 WHERE id = $1::uuid`,
		groupID,
	)
	return err
}

func syncGroupIntegrantesTx(tx *sql.Tx, groupID string) error {
	_, err := tx.Exec(
		`UPDATE groups
		 SET integrantes = (
			SELECT COUNT(*)
			FROM group_members gm
			WHERE gm.group_id = $1::uuid
		)
		 WHERE id = $1::uuid`,
		groupID,
	)
	return err
}

func resolveGroupIDByName(db *sql.DB, groupNombre string) (string, error) {
	var groupID string
	err := db.QueryRow(
		`SELECT id::text
		 FROM groups
		 WHERE nombre = $1
		 ORDER BY id
		 LIMIT 1`,
		groupNombre,
	).Scan(&groupID)
	if err != nil {
		return "", err
	}
	return groupID, nil
}

type validationError struct {
	message string
}

func (v *validationError) Error() string {
	return v.message
}
