package storage

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	"familyflix/internal/db"
)

func SaveTempUpload(file multipart.File, header *multipart.FileHeader, targetDir string) (string, error) {
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	out, err := os.CreateTemp(targetDir, "upload-*"+ext)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, file); err != nil {
		closeErr := out.Close()
		removeErr := os.Remove(out.Name())
		return "", errors.Join(err, closeErr, removeErr)
	}
	if err := out.Close(); err != nil {
		removeErr := os.Remove(out.Name())
		return "", errors.Join(err, removeErr)
	}
	return out.Name(), nil
}

func ValidateMovieFile(filePath string) error {
	if !db.SupportedFile(filePath) {
		return fmt.Errorf("unsupported file type: %s", filepath.Ext(filePath))
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return fmt.Errorf("file is empty")
	}
	return nil
}
