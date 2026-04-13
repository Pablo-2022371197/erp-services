package database

import (
	"database/sql"
	"fmt"
	"time"

	"groups/internal/config"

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
		"fn_create_group_v2(text,text,text,text)",
		"fn_create_group(text,text,text,integer,integer,text)",
		"fn_update_group(uuid,text,text,text,text)",
		"fn_delete_group(uuid)",
		"fn_add_group_member_by_ids(uuid,uuid)",
		"fn_add_group_member(text,text)",
		"fn_get_group_with_members_by_id(uuid)",
		"fn_get_groups_with_members()",
		"fn_get_groups_with_members_by_user_id(uuid)",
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

	return nil
}
