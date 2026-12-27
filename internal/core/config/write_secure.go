package config

import (
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// WriteFileSecure writes a file with specific permissions atomically.
// Syncs before rename so a crash cannot leave a truncated file, cleans up
// the temp file on any failure (including rename), and retries transiently
// on Windows where another reader/indexer can briefly hold the target open.
func WriteFileSecure(path string, data []byte, perm os.FileMode) (err error) {
	dir := filepath.Dir(path)
	tmpFile, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()

	defer func() {
		if err != nil {
			_ = os.Remove(tmpPath)
		}
	}()

	if err = tmpFile.Chmod(perm); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if _, err = tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err = tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err = tmpFile.Close(); err != nil {
		return err
	}

	const attempts = 10
	for attempt := 0; attempt < attempts; attempt++ {
		if err = os.Rename(tmpPath, path); err == nil {
			return nil
		}
		if runtime.GOOS != "windows" {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 10 * time.Millisecond)
	}
	return err
}
