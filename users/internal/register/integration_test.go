package register

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestRegisterIntegrationSuccessAndDuplicate(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN no definido; se omite prueba de integracion")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("no se pudo abrir db: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		t.Fatalf("no se pudo conectar db: %v", err)
	}

	repo := NewSQLRepository(db, 5*time.Second)
	service := NewService(repo, 5*time.Second)

	email := fmt.Sprintf("integration.%d@example.com", time.Now().UnixNano())

	req := RegisterRequest{
		Username:        "integration.user",
		FullName:        "Integration User",
		Email:           email,
		Password:        "Password123!",
		ConfirmPassword: "Password123!",
		AcceptTerms:     true,
	}

	result, appErr := service.Register(context.Background(), req)
	if appErr != nil {
		t.Fatalf("registro exitoso esperado, error: %+v", appErr)
	}

	if result.UserID == "" {
		t.Fatalf("se esperaba userId no vacio")
	}

	_, duplicateErr := service.Register(context.Background(), req)
	if duplicateErr == nil {
		t.Fatalf("se esperaba error de duplicado")
	}

	if duplicateErr.StatusCode != 409 || duplicateErr.IntOpCode != 1001 {
		t.Fatalf("se esperaba 409/1001, obtuvo %d/%d", duplicateErr.StatusCode, duplicateErr.IntOpCode)
	}

	_, _ = db.Exec(`DELETE FROM users WHERE id = $1`, result.UserID)
}
