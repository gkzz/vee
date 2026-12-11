package evidence

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func Install(ctx context.Context, source, destination string, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, snapshot, err := Read(source)
	if err != nil {
		return err
	}
	if issue := snapshot.FreshnessIssue(now); issue != "" {
		return fmt.Errorf("%s: %q", issue, source)
	}
	dir := filepath.Dir(destination)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lockPath := destination + ".lock"
	lock, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("lock evidence destination: %w", err)
	}
	defer os.Remove(lockPath)
	if err := lock.Close(); err != nil {
		return err
	}

	_, installed, err := Read(destination)
	switch {
	case err == nil && installed.Source == snapshot.Source:
		olderDataset := installed.DatasetUpdatedAt != nil && snapshot.DatasetUpdatedAt.Before(*installed.DatasetUpdatedAt)
		if snapshot.GeneratedAt.Before(installed.GeneratedAt) || olderDataset {
			return fmt.Errorf("evidence_downgrade: %q is older than %q", source, destination)
		}
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("read installed evidence: %w", err)
	}

	return writeAtomic(ctx, destination, data)
}

func writeAtomic(ctx context.Context, destination string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(destination), ".vee-evidence-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if _, err := temp.Write(data); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), destination)
}
