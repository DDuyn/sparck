package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// CredentialsFileName es el nombre del archivo de secretos, junto al YAML en la
// carpeta de usuario.
const CredentialsFileName = "credentials.json"

// DefaultCredentialsPath es donde se guardan los secretos por defecto:
// credentials.json en la carpeta de usuario de Sparck.
func DefaultCredentialsPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: user config dir: %w", err)
	}
	return filepath.Join(base, "sparck", CredentialsFileName), nil
}

// LoadCredentials lee los secretos (nombre → valor). Un archivo que no existe
// no tiene ninguno.
func LoadCredentials(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("config: credentials: %w", err)
	}
	creds := map[string]string{}
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, fmt.Errorf("config: credentials: parse %s: %w", path, err)
	}
	return creds, nil
}

// SaveCredential guarda (o sustituye) el secreto name en path, de forma atómica
// y con permisos 0600. Crea la carpeta si no existe.
func SaveCredential(path, name, value string) (err error) {
	creds, err := LoadCredentials(path)
	if err != nil {
		return err
	}
	creds[name] = value
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return fmt.Errorf("config: credentials: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("config: credentials: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".credentials-*.tmp") // CreateTemp ya usa 0600
	if err != nil {
		return fmt.Errorf("config: credentials: %w", err)
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o600)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("config: credentials: save %s: %w", path, err)
	}
	return nil
}

// Hint devuelve los últimos caracteres de un secreto, lo único que la
// interfaz puede mostrar de él. Un secreto corto no revela nada.
func Hint(secret string) string {
	const n = 4
	if len(secret) <= n*2 {
		return ""
	}
	return secret[len(secret)-n:]
}
