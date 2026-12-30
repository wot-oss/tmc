//go:build windows

package utils

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func convertToNativeLineEndings(b []byte) []byte {
	if len(b) == 0 {
		return b
	}
	return bytes.ReplaceAll(b, []byte{'\n'}, []byte{'\r', '\n'})
}

func atomicWriteFile(name string, data []byte, perm os.FileMode) (retErr error) {
	const maxRetries = 5
	dir := filepath.Dir(name)
	temp, err := os.CreateTemp(dir, filepath.Base(name)+".*.temp")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.Remove(temp.Name()); err != nil && !errors.Is(err, os.ErrNotExist) {
			retErr = errors.Join(retErr, fmt.Errorf("failed to remove temporary file: %w", err))
		}
	}()
	if err := temp.Close(); err != nil {
		return fmt.Errorf("failed to close temporary file: %w", err)
	}
	if err := os.WriteFile(temp.Name(), data, perm); err != nil {
		return err
	}
	if err != nil {
		return err
	}
	var renameErr error
	for i := 0; i < maxRetries; i++ {
		renameErr = os.Rename(temp.Name(), name)
		if renameErr == nil {
			return nil
		}
	}
	return renameErr
}
