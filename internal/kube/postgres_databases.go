package kube

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/util/wait"

	"github.com/pyahu/cli/pkg/schema"
)

// postgresSeedsTableSQL records, in the postgres database, every database whose
// seed has run. It lives with the data, so it stays true across pod restarts
// and is lost only with the volume.
const postgresSeedsTableSQL = `CREATE TABLE IF NOT EXISTS public.pyahu_seeds (database name PRIMARY KEY, seeded_at timestamptz NOT NULL DEFAULT now())`

// ReconcilePostgresDatabases creates every database of the stack file that the
// server does not have yet and runs its seed once: in one transaction, with its
// seedVariables as psql variables, recorded in pyahu_seeds when it commits. A
// second `up` runs nothing, a database added to the file later is created and
// seeded alone, and a seed that failed rolls back and runs again next time.
func (c *Client) ReconcilePostgresDatabases(ctx context.Context, stack *schema.Stack, stackDir string) error {
	if err := wait.PollUntilContextTimeout(ctx, 2*time.Second, 3*time.Minute, true, func(ctx context.Context) (bool, error) {
		_, err := c.postgresPrimaryPod(ctx, stack)
		return err == nil, nil
	}); err != nil {
		return fmt.Errorf("wait for the postgres primary: %w", err)
	}

	exists, err := c.psql(ctx, stack, "postgres", nil, "-c", "SELECT to_regclass('public.pyahu_seeds') IS NOT NULL")
	if err != nil {
		return err
	}
	if exists != "t" {
		// A volume initialised by an earlier CLI ran the seeds in its init
		// script: count the databases it created as seeded.
		if _, err := c.psql(ctx, stack, "postgres", nil, "-c", postgresSeedsTableSQL); err != nil {
			return err
		}
		if names := seededNames(stack.Services.Postgres.Databases); len(names) > 0 {
			sql := "INSERT INTO public.pyahu_seeds (database) SELECT datname FROM pg_database WHERE datname IN (" + names + ") ON CONFLICT DO NOTHING"
			if _, err := c.psql(ctx, stack, "postgres", nil, "-c", sql); err != nil {
				return err
			}
		}
	}

	for _, db := range stack.Services.Postgres.Databases {
		if err := c.ensurePostgresDatabase(ctx, stack, db); err != nil {
			return err
		}
		if db.Seed == "" {
			continue
		}
		seeded, err := c.psql(ctx, stack, "postgres", nil, "-c", "SELECT count(*) FROM public.pyahu_seeds WHERE database = '"+db.Name+"'")
		if err != nil {
			return err
		}
		if seeded != "0" {
			continue
		}
		content, err := os.ReadFile(filepath.Join(stackDir, db.Seed))
		if err != nil {
			return fmt.Errorf("read seed for database %s: %w", db.Name, err)
		}
		args := []string{"--single-transaction"}
		for _, name := range sortedKeys(db.SeedVariables) {
			args = append(args, "-v", name+"="+db.SeedVariables[name])
		}
		args = append(args, "-f", "-")
		if _, err := c.psql(ctx, stack, db.Name, bytes.NewReader(content), args...); err != nil {
			return fmt.Errorf("seed database %s from %s: %w", db.Name, db.Seed, err)
		}
		if _, err := c.psql(ctx, stack, "postgres", nil, "-c", "INSERT INTO public.pyahu_seeds (database) VALUES ('"+db.Name+"') ON CONFLICT DO NOTHING"); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) ensurePostgresDatabase(ctx context.Context, stack *schema.Stack, db schema.DatabaseConfig) error {
	owner := db.Owner
	if owner == "" {
		owner = stack.PostgresUser()
	}
	if owner != stack.PostgresUser() {
		found, err := c.psql(ctx, stack, "postgres", nil, "-c", "SELECT count(*) FROM pg_roles WHERE rolname = '"+owner+"'")
		if err != nil {
			return err
		}
		if found == "0" {
			if _, err := c.psql(ctx, stack, "postgres", nil, "-c", `CREATE ROLE "`+owner+`"`); err != nil {
				return err
			}
		}
	}
	found, err := c.psql(ctx, stack, "postgres", nil, "-c", "SELECT count(*) FROM pg_database WHERE datname = '"+db.Name+"'")
	if err != nil {
		return err
	}
	if found != "0" {
		return nil
	}
	_, err = c.psql(ctx, stack, "postgres", nil, "-c", `CREATE DATABASE "`+db.Name+`" OWNER "`+owner+`"`)
	return err
}

// psql runs psql on the primary as the admin user over the local socket.
// Database and role names are validated as identifiers by the schema, so they
// can be written into the SQL; seed variables are passed as arguments.
func (c *Client) psql(ctx context.Context, stack *schema.Stack, database string, stdin io.Reader, args ...string) (string, error) {
	command := append([]string{"psql", "-X", "-q", "-tA", "-v", "ON_ERROR_STOP=1", "-U", stack.PostgresUser(), "-d", database}, args...)
	var out bytes.Buffer
	if err := c.execPostgresPrimary(ctx, stack, command, stdin, &out); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

func seededNames(databases []schema.DatabaseConfig) string {
	var names []string
	for _, db := range databases {
		if db.Seed != "" {
			names = append(names, "'"+db.Name+"'")
		}
	}
	return strings.Join(names, ", ")
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
