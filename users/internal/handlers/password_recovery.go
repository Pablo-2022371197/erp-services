package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"strconv"
	"strings"

	"users/internal/httpx"
)

const forgotPasswordGenericMessage = "Si el correo existe, se envio un enlace de recuperacion."

type forgotPasswordRequest struct {
	Email        string `json:"email"`
	ResetURLBase string `json:"resetUrlBase"`
}

type resetPasswordRequest struct {
	Token           string `json:"token"`
	NewPassword     string `json:"newPassword"`
	ConfirmPassword string `json:"confirmPassword"`
	Email           string `json:"email"`
}

func (h *Handler) HandleForgotPassword(w http.ResponseWriter, r *http.Request) {
	if !isJSONContentType(r.Header.Get("Content-Type")) {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "Content-Type debe ser application/json"}})
		return
	}

	var req forgotPasswordRequest
	if err := httpx.DecodeBody(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, opCodePayloadInvalid, []map[string]string{{"message": "JSON invalido"}})
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	resetURLBase := normalizeResetURLBase(req.ResetURLBase)

	if email == "" {
		httpx.WriteJSON(w, http.StatusOK, opCodeOK, []map[string]string{{"message": forgotPasswordGenericMessage}})
		return
	}

	expiresMinutes := h.cfg.PasswordResetExpiresMinutes
	if expiresMinutes <= 0 {
		expiresMinutes = 15
	}

	var returnedEmail sql.NullString
	var userID sql.NullString
	var token sql.NullString
	var resetURL sql.NullString
	var expiresAt sql.NullTime

	err := h.db.QueryRowContext(
		r.Context(),
		`SELECT email, user_id::text, reset_token, reset_url, expires_at
		 FROM fn_forgot_password($1, $2, $3)
		 LIMIT 1`,
		email,
		resetURLBase,
		expiresMinutes,
	).Scan(&returnedEmail, &userID, &token, &resetURL, &expiresAt)
	if err != nil {
		log.Printf("error en fn_forgot_password para %s: %v", email, err)
		httpx.WriteJSON(w, http.StatusOK, opCodeOK, []map[string]string{{"message": forgotPasswordGenericMessage}})
		return
	}

	if userID.Valid && strings.TrimSpace(userID.String) != "" && resetURL.Valid && strings.TrimSpace(resetURL.String) != "" {
		resolvedEmail := email
		if returnedEmail.Valid && strings.TrimSpace(returnedEmail.String) != "" {
			resolvedEmail = strings.TrimSpace(returnedEmail.String)
		}

		fullName := h.lookupUserNameByID(r.Context(), userID.String)
		if sendErr := h.sendPasswordRecoveryEmail(resolvedEmail, fullName, resetURL.String, expiresMinutes); sendErr != nil {
			log.Printf("error enviando correo de recuperacion para %s: %v", resolvedEmail, sendErr)
		}
	}

	httpx.WriteJSON(w, http.StatusOK, opCodeOK, []map[string]string{{"message": forgotPasswordGenericMessage}})
}

func (h *Handler) HandleResetPassword(w http.ResponseWriter, r *http.Request) {
	if !isJSONContentType(r.Header.Get("Content-Type")) {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "Content-Type debe ser application/json"}})
		return
	}

	var req resetPasswordRequest
	if err := httpx.DecodeBody(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, opCodePayloadInvalid, []map[string]string{{"message": "JSON invalido"}})
		return
	}

	token := strings.TrimSpace(req.Token)
	if token == "" || req.NewPassword == "" || req.ConfirmPassword == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "token, newPassword y confirmPassword son obligatorios"}})
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	var emailParam any
	if email != "" {
		emailParam = email
	}

	var success bool
	var message string
	var userID sql.NullString
	err := h.db.QueryRowContext(
		r.Context(),
		`SELECT success, message, user_id::text
		 FROM fn_reset_password($1, $2, $3, $4)
		 LIMIT 1`,
		token,
		req.NewPassword,
		req.ConfirmPassword,
		emailParam,
	).Scan(&success, &message, &userID)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "error restableciendo contrasena"}})
		return
	}

	if !success {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": message}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, opCodeOK, []map[string]string{{"message": message}})
}

func (h *Handler) lookupUserNameByID(ctx context.Context, userID string) string {
	name := "Usuario"
	err := h.db.QueryRowContext(
		ctx,
		`SELECT COALESCE(name, 'Usuario') FROM users WHERE id = $1::uuid LIMIT 1`,
		userID,
	).Scan(&name)
	if err != nil {
		return "Usuario"
	}

	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "Usuario"
	}
	return trimmed
}

func (h *Handler) sendPasswordRecoveryEmail(toEmail, fullName, resetURL string, expiresMinutes int) error {
	host := strings.TrimSpace(h.cfg.SMTPHost)
	port := strings.TrimSpace(h.cfg.SMTPPort)
	fromRaw := strings.TrimSpace(h.cfg.SMTPFrom)

	if host == "" || fromRaw == "" {
		log.Printf("correo de recuperacion no enviado: SMTP no configurado (to=%s, url=%s)", toEmail, resetURL)
		return nil
	}
	if port == "" {
		port = "587"
	}

	parsedFrom, err := mail.ParseAddress(fromRaw)
	if err != nil {
		return fmt.Errorf("smtp from invalido: %w", err)
	}

	parsedTo, err := mail.ParseAddress(strings.TrimSpace(toEmail))
	if err != nil {
		return fmt.Errorf("destinatario invalido: %w", err)
	}

	envelopeFrom := parsedFrom.Address
	headerFrom := parsedFrom.String()
	envelopeTo := parsedTo.Address
	headerTo := parsedTo.String()

	templateHTML := h.loadPasswordRecoveryTemplate()
	if strings.TrimSpace(fullName) == "" {
		fullName = "Usuario"
	}
	if expiresMinutes <= 0 {
		expiresMinutes = 15
	}

	replaced := strings.NewReplacer(
		"{{appName}}", strings.TrimSpace(h.cfg.PasswordRecoveryAppName),
		"{{fullName}}", fullName,
		"{{resetUrl}}", resetURL,
		"{{expiresMinutes}}", strconv.Itoa(expiresMinutes),
	).Replace(templateHTML)

	subject := "Recuperacion de contrasena"
	message := "From: " + headerFrom + "\r\n" +
		"To: " + headerTo + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/html; charset=UTF-8\r\n\r\n" +
		replaced

	smtpAddr := net.JoinHostPort(host, port)
	var auth smtp.Auth
	if strings.TrimSpace(h.cfg.SMTPUser) != "" {
		auth = smtp.PlainAuth("", strings.TrimSpace(h.cfg.SMTPUser), h.cfg.SMTPPassword, host)
	}

	if err := smtp.SendMail(smtpAddr, auth, envelopeFrom, []string{envelopeTo}, []byte(message)); err != nil {
		return fmt.Errorf("smtp send failed: %w", err)
	}

	return nil
}

func (h *Handler) loadPasswordRecoveryTemplate() string {
	defaultHTML := `<html><body><p>Hola {{fullName}},</p><p>Recibimos una solicitud para recuperar tu contrasena en {{appName}}.</p><p>Haz clic en el siguiente enlace para restablecerla:</p><p><a href="{{resetUrl}}">Restablecer contrasena</a></p><p>Este enlace expira en {{expiresMinutes}} minutos.</p><p>Si no solicitaste este cambio, ignora este mensaje.</p></body></html>`

	path := strings.TrimSpace(h.cfg.PasswordRecoveryTemplatePath)
	if path == "" {
		return defaultHTML
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return defaultHTML
	}

	template := strings.TrimSpace(string(content))
	if template == "" {
		return defaultHTML
	}

	return template
}

func normalizeResetURLBase(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}

	if parsed.Hostname() != "127.0.0.1" {
		return trimmed
	}

	port := parsed.Port()
	if port == "" {
		parsed.Host = "localhost"
	} else {
		parsed.Host = "localhost:" + port
	}

	return parsed.String()
}
