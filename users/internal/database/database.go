package database

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	"users/internal/config"

	_ "github.com/lib/pq"
)

func BuildPostgresDSN(cfg config.Config) string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		cfg.DBHost,
		cfg.DBPort,
		cfg.DBUser,
		cfg.DBPassword,
		cfg.DBName,
		cfg.DBSSLMode,
	)
}

func Connect(cfg config.Config) (*sql.DB, error) {
	db, err := sql.Open("postgres", BuildPostgresDSN(cfg))
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}

func EnsureSchema(db *sql.DB) error {
	requiredFunctions := []string{
		"fn_login(text,text)",
		"fn_register_user(text,text,text,text,text,text,text[])",
		"fn_create_user(text,text,text,text,text,text,date,text,text,text,text,text,text,text,text[])",
		"fn_get_user_permissions_by_email(text)",
		"fn_forgot_password(text,text,integer)",
		"fn_reset_password(text,text,text,text)",
	}

	for _, signature := range requiredFunctions {
		var exists bool
		err := db.QueryRow(`SELECT to_regprocedure($1) IS NOT NULL`, signature).Scan(&exists)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("funcion requerida no encontrada: %s", signature)
		}
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS auth_revoked_tokens (
			jti TEXT PRIMARY KEY,
			token_type TEXT NOT NULL,
			user_id UUID,
			expires_at TIMESTAMPTZ NOT NULL,
			revoked_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`); err != nil {
		return fmt.Errorf("error creando tabla de revocacion de tokens: %w", err)
	}

	result, err := db.Exec(`
		UPDATE user_credentials
		SET password = crypt(password, gen_salt('bf'))
		WHERE password IS NOT NULL
		  AND password <> ''
		  AND password NOT LIKE '$2%';
	`)
	if err != nil {
		return fmt.Errorf("error migrando passwords legacy a bcrypt: %w", err)
	}

	if rows, err := result.RowsAffected(); err == nil && rows > 0 {
		log.Printf("migracion de contrasenas legacy completada: %d registro(s) actualizados", rows)
	}

	return nil
}
