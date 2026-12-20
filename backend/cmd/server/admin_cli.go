package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"smallroastery/internal/auth"
)

func emailFlag(name string, args []string, stderr io.Writer) (string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	email := fs.String("email", "", "admin email address")
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if *email == "" {
		return "", fmt.Errorf("usage: server %s --email <email>", name)
	}
	return *email, nil
}

// adminCreate registers an admin and prints the generated password once to stdout.
func adminCreate(ctx context.Context, svc *auth.Service, args []string, stdout, stderr io.Writer) error {
	email, err := emailFlag("admin-create", args, stderr)
	if err != nil {
		return err
	}
	normalized, err := auth.NormalizeEmail(email)
	if err != nil {
		return fmt.Errorf("invalid email %q", email)
	}
	password, err := svc.CreateAdmin(ctx, normalized)
	switch {
	case errors.Is(err, auth.ErrEmailTaken):
		return fmt.Errorf("%s is already registered", normalized)
	case err != nil:
		return err
	}
	fmt.Fprintf(stdout, "Admin created: %s\nPassword (shown once): %s\n", normalized, password)
	return nil
}

// adminResetPassword replaces the password, revokes all sessions, and prints the new password once.
func adminResetPassword(ctx context.Context, svc *auth.Service, args []string, stdout, stderr io.Writer) error {
	email, err := emailFlag("admin-reset-password", args, stderr)
	if err != nil {
		return err
	}
	normalized, err := auth.NormalizeEmail(email)
	if err != nil {
		return fmt.Errorf("invalid email %q", email)
	}
	password, err := svc.ResetPassword(ctx, normalized)
	switch {
	case errors.Is(err, auth.ErrNotFound):
		return fmt.Errorf("no admin with email %s", normalized)
	case err != nil:
		return err
	}
	fmt.Fprintf(stdout, "Admin password reset: %s\nPassword (shown once): %s\n", normalized, password)
	return nil
}
