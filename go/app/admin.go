package app

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
)

// ErrAdminExists is returned when the account to create already exists.
var ErrAdminExists = errors.New("account already exists")

// errAdminNoDB is returned when DB_URL is not set.
var errAdminNoDB = errors.New("create-admin: DB_URL is not set")

// ErrAdminUsage is returned for invalid create-admin arguments.
var ErrAdminUsage = errors.New("usage: emma create-admin --email ADDRESS [--first-name NAME] [--last-name NAME] (password from EMMA_ADMIN_PASSWORD or the first line of stdin)")

// CreateAdmin is the "create-admin" command: it creates a local EMMA
// account with the administrator role and no organization (org_id 0), so
// that the first administrator can sign in and create the other accounts.
func CreateAdmin(ctx context.Context, args []string, stdin io.Reader) error {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		return errAdminNoDB
	}
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("create-admin: open database: %w", err)
	}
	defer pool.Close()
	u, err := CreateAdminAccount(ctx, data.NewModels(pool).Users, args, os.Getenv("EMMA_ADMIN_PASSWORD"), stdin, auth.BcryptCost)
	if err != nil {
		return err
	}
	logger.Info("administrator account created", "email", u.Email, "id", u.ID)
	return nil
}

// CreateAdminAccount parses the create-admin arguments and creates the
// account with users (bcrypt at cost).
func CreateAdminAccount(ctx context.Context, users data.UserModel, args []string, password string, stdin io.Reader, cost int) (*data.User, error) {
	fs := flag.NewFlagSet("create-admin", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	email := fs.String("email", "", "account email address")
	first := fs.String("first-name", "", "first name")
	last := fs.String("last-name", "", "last name")
	if err := fs.Parse(args); err != nil || strings.TrimSpace(*email) == "" {
		return nil, ErrAdminUsage
	}
	if password == "" && stdin != nil {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("create-admin: read password: %w", err)
		}
		password = strings.TrimRight(line, "\r\n")
	}
	if password == "" {
		return nil, ErrAdminUsage
	}
	acct := data.NormalizeEmail(*email)
	if _, err := users.FindByEmail(ctx, acct); err == nil {
		return nil, fmt.Errorf("create-admin: %s: %w", acct, ErrAdminExists)
	} else if !errors.Is(err, data.ErrRecordNotFound) {
		return nil, err
	}
	users.Hasher = func(pw string) (string, error) { return auth.HashPassword(pw, cost) }
	attr := map[string]string{
		"email":      acct,
		"first_name": *first,
		"last_name":  *last,
		"role":       authz.RoleAdministrator,
		"org_id":     "0",
		"status":     "active",
		"password":   password,
	}
	u := &data.User{}
	if err := users.Assign(u, attr); err != nil {
		return nil, fmt.Errorf("create-admin: %w", err)
	}
	created, err := users.Create(ctx, u)
	if err != nil {
		return nil, fmt.Errorf("create-admin: %w", err)
	}
	return created, nil
}
