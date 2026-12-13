package config

import (
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// The bundled shapes for the two optional files. They are written into a project
// by Scaffold so `ctxforge init` leaves a ready-to-edit configuration behind
// instead of a .example the user has to copy by hand.
//
//go:embed templates/ctxforge.config.json
var configTemplate []byte

//go:embed templates/ctxforge.env
var envTemplate []byte

// Scaffold writes <root>/ctxforge.config.json and <root>/ctxforge.env from the
// bundled templates, creating only the files that are missing so a user's edited
// configuration is never overwritten. It returns the paths it created, in order;
// an already-present file is skipped silently.
func Scaffold(root string) ([]string, error) {
	var created []string
	for _, f := range []struct {
		name string
		data []byte
	}{
		{FileName, configTemplate},
		{EnvFileName, envTemplate},
	} {
		path := filepath.Join(root, f.name)
		switch err := writeIfMissing(path, f.data); {
		case err == nil:
			created = append(created, path)
		case errors.Is(err, fs.ErrExist):
			// Keep the user's file: Scaffold never overwrites.
		default:
			return created, err
		}
	}
	return created, nil
}

// writeIfMissing creates path from data only when it does not already exist.
// O_EXCL makes this race-free and means an existing path (including a symlink)
// is left untouched, so Scaffold never overwrites or follows one.
func writeIfMissing(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		return errors.Join(writeErr, closeErr)
	}
	return nil
}
