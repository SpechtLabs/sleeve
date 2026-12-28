package engine

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	keepBackups = 7
	backupCheck = time.Hour
)

// Backups writes a copy of the database to dir once a day and keeps the last
// seven.
func (e *Engine) Backups(ctx context.Context, dir string) error {
	t := time.NewTicker(backupCheck)
	defer t.Stop()
	for {
		if err := e.backup(ctx, dir, time.Now().Format(time.DateOnly)); err != nil {
			e.Log.ErrorContext(ctx, "can't back up the database", slog.Any("error", err))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

func (e *Engine) backup(ctx context.Context, dir, day string) error {
	if err := makeDir(dir); err != nil {
		return err
	}
	to := filepath.Join(dir, "sleeve-"+day+".db")
	if exists(to) {
		return nil
	}
	_ = os.Remove(to + ".part") // from a backup that broke off
	if err := e.DB.Backup(ctx, to+".part"); err != nil {
		return err
	}
	if err := os.Rename(to+".part", to); err != nil {
		return fmt.Errorf("keep the backup: %w", err)
	}
	es, err := os.ReadDir(dir) // sorted by name, and so by day
	if err != nil {
		return fmt.Errorf("look at the backups: %w", err)
	}
	es = slices.DeleteFunc(es, func(x os.DirEntry) bool {
		return !strings.HasPrefix(x.Name(), "sleeve-") || !strings.HasSuffix(x.Name(), ".db")
	})
	for _, x := range es[:max(0, len(es)-keepBackups)] {
		if err := os.Remove(filepath.Join(dir, x.Name())); err != nil {
			return fmt.Errorf("remove an old backup: %w", err)
		}
	}
	return nil
}
