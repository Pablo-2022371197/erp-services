package register

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"
)

var ErrEmailAlreadyExists = errors.New("email already exists")

const insertUserSQL = `
INSERT INTO users (
	name,
	role,
	department,
	phone,
	join_date,
	status,
	address,
	city,
	country,
	bio,
	linkedin,
	github
) VALUES (
	$1,
	$2,
	$3,
	$4,
	CURRENT_DATE,
	$5,
	$6,
	$7,
	$8,
	$9,
	$10,
	$11
)
RETURNING id::text;
`

const insertCredentialSQL = `
INSERT INTO user_credentials (
	user_id,
	email,
	password
) VALUES (
	$1,
	$2,
	$3
);
`

type Repository interface {
	Register(ctx context.Context, input RegisterInput) (string, error)
}

type SQLRepository struct {
	db      *sql.DB
	timeout time.Duration
}

func NewSQLRepository(db *sql.DB, timeout time.Duration) *SQLRepository {
	return &SQLRepository{db: db, timeout: timeout}
}

func (r *SQLRepository) Register(ctx context.Context, input RegisterInput) (string, error) {
	txCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	tx, err := r.db.BeginTx(txCtx, &sql.TxOptions{})
	if err != nil {
		return "", err
	}

	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var userID string
	err = tx.QueryRowContext(
		txCtx,
		insertUserSQL,
		input.Name,
		input.Role,
		input.Department,
		input.Phone,
		input.Status,
		input.Address,
		input.City,
		input.Country,
		input.Bio,
		input.LinkedIn,
		input.Github,
	).Scan(&userID)
	if err != nil {
		if isDuplicateEmailError(err) {
			return "", ErrEmailAlreadyExists
		}
		return "", err
	}

	_, err = tx.ExecContext(txCtx, insertCredentialSQL, userID, input.Email, input.PasswordHash)
	if err != nil {
		if isDuplicateEmailError(err) {
			return "", ErrEmailAlreadyExists
		}
		return "", err
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}

	committed = true
	return userID, nil
}

func isDuplicateEmailError(err error) bool {
	var pgErr *pq.Error
	if errors.As(err, &pgErr) {
		return string(pgErr.Code) == "23505"
	}
	return false
}
