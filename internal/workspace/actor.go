package workspace

import (
	"context"
	"fmt"
)

// LocalActor returns the persistent installation identity from the device
// catalog. The singleton insertion is safe across concurrent launchers.
func (s *Store) LocalActor(ctx context.Context) (string, error) {
	id, err := newID("ACT-")
	if err != nil {
		return "", err
	}
	if _, err = s.db.ExecContext(ctx, `INSERT INTO local_actor(singleton,id) VALUES(1,?) ON CONFLICT(singleton) DO NOTHING`, id); err != nil {
		return "", fmt.Errorf("create local actor: %w", err)
	}
	if err = s.db.QueryRowContext(ctx, `SELECT id FROM local_actor WHERE singleton=1`).Scan(&id); err != nil {
		return "", fmt.Errorf("read local actor: %w", err)
	}
	return id, nil
}
