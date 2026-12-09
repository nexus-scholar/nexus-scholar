package nexus

import (
	"context"
	"fmt"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/session"
	"os"
)

func Migrations() []db.Migration {
	return []db.Migration{{Name: "0001_sessions", Run: session.CreateTable}, {Name: "0002_audit_runs", Run: migrate}, {Name: "0003_workspaces", Run: migrateWorkspace}}
}

func Seeders() []laravel.Seeder {
	return []laravel.Seeder{{Name: "database", Run: seedDemo}}
}

func migrate(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE audit_runs (
 id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, source_sha TEXT NOT NULL, protocol_raw_sha TEXT NOT NULL,
 protocol_canonical_sha TEXT NOT NULL, artifact_sha TEXT NOT NULL, source BLOB NOT NULL,
 protocol BLOB NOT NULL, artifact BLOB NOT NULL, imported_at TEXT NOT NULL
	)`)
	if err == nil {
		_, err = db.Exec(ctx, `CREATE UNIQUE INDEX audit_runs_workspace_source ON audit_runs(workspace_id,source_sha)`)
	}
	return err
}

func migrateWorkspace(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE users(id TEXT PRIMARY KEY,email TEXT UNIQUE NOT NULL,name TEXT NOT NULL,password_salt TEXT NOT NULL,password_hash TEXT NOT NULL)`,
		`CREATE TABLE workspaces(id TEXT PRIMARY KEY,name TEXT NOT NULL,created_by TEXT NOT NULL)`,
		`CREATE TABLE memberships(workspace_id TEXT NOT NULL,user_id TEXT NOT NULL,role TEXT NOT NULL CHECK(role IN ('owner','member')),PRIMARY KEY(workspace_id,user_id))`,
		`CREATE TABLE native_imports(id TEXT PRIMARY KEY,workspace_id TEXT NOT NULL,manifest_sha TEXT NOT NULL,bundle_sha TEXT NOT NULL,bundle BLOB NOT NULL,imported_at TEXT NOT NULL,UNIQUE(workspace_id,manifest_sha))`,
		`CREATE TABLE native_import_files(import_id TEXT NOT NULL,path TEXT NOT NULL,sha256 TEXT NOT NULL,raw BLOB NOT NULL,PRIMARY KEY(import_id,path))`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func origin() string { return fmt.Sprintf("127.0.0.1:%s", os.Getenv("SERVER_PORT")) }
