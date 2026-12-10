package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// stagingGrace keeps recently touched staging directories so a concurrent
// launcher is never cleaned up underneath an in-flight operation.
const stagingGrace = 24 * time.Hour

// cleanup is best effort: a damaged workspace must not prevent the others from
// opening. It removes expired previews that no confirmed protocol references
// and staging directories left behind by interrupted operations.
func (s *Store) cleanup(ctx context.Context, now time.Time) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,actor FROM workspace_catalog`)
	if err == nil {
		type owner struct{ id, actor string }
		var owners []owner
		for rows.Next() {
			var o owner
			if rows.Scan(&o.id, &o.actor) == nil {
				owners = append(owners, o)
			}
		}
		rows.Close()
		for _, o := range owners {
			s.purgeExpiredPreviews(ctx, o.actor, o.id, now)
		}
	}
	s.removeAbandonedStaging(ctx, now)
}

// purgeExpiredPreviews deletes previews past their expiry that no protocol
// version references. A confirmed preview stays so its receipt remains
// replayable and verifiable.
func (s *Store) purgeExpiredPreviews(ctx context.Context, actor, id string, now time.Time) {
	db, err := s.auditDB(ctx, actor, id)
	if err != nil {
		return
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id,expires_at FROM previews WHERE id NOT IN (SELECT preview_id FROM protocol_versions)`)
	if err != nil {
		return
	}
	var expired []string
	for rows.Next() {
		var previewID, expires string
		if rows.Scan(&previewID, &expires) != nil {
			rows.Close()
			return
		}
		if at, parseErr := time.Parse(time.RFC3339Nano, expires); parseErr == nil && !now.Before(at) {
			expired = append(expired, previewID)
		}
	}
	rows.Close()
	for _, previewID := range expired {
		if _, err := tx.ExecContext(ctx, `DELETE FROM previews WHERE id=?`, previewID); err != nil {
			return
		}
	}
	_ = tx.Commit()
}

// removeAbandonedStaging deletes old restore- and backup- directories that the
// catalog and restore ledger do not reference.
func (s *Store) removeAbandonedStaging(ctx context.Context, now time.Time) {
	referenced := map[string]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT staged_directory FROM restore_operations UNION SELECT path FROM workspace_catalog WHERE path<>''`)
	if err != nil {
		return
	}
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil {
			referenced[filepath.Base(name)] = true
		}
	}
	rows.Close()
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || referenced[name] || !(strings.HasPrefix(name, "restore-") || strings.HasPrefix(name, "backup-")) {
			continue
		}
		info, err := entry.Info()
		if err != nil || now.Sub(info.ModTime()) < stagingGrace {
			continue
		}
		_ = os.RemoveAll(filepath.Join(s.root, name))
	}
}
