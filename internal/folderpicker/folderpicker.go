// Package folderpicker abre el selector de carpetas del sistema operativo. Es el
// único paquete que lanza diálogos del sistema.
package folderpicker

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os/exec"
	"runtime"
	"strings"
)

// runFunc lanza un comando y devuelve su salida estándar y de error. Es la
// costura de los tests.
type runFunc func(ctx context.Context, name string, args ...string) (stdout, stderr string, err error)

// Picker abre el selector de carpetas del sistema en el que corre.
type Picker struct {
	goos string
	run  runFunc
}

// New devuelve el selector del sistema actual.
func New() *Picker { return newPicker(runtime.GOOS, execRun) }

func newPicker(goos string, run runFunc) *Picker { return &Picker{goos: goos, run: run} }

// Available dice si el sistema tiene selector de carpetas.
func (p *Picker) Available() bool { return p.goos == "darwin" || p.goos == "windows" }

// Pick abre el diálogo en initial y devuelve la carpeta elegida. Si la persona
// cancela devuelve picked=false sin error; un fallo del diálogo es un error.
// El diálogo se cierra si ctx se cancela.
func (p *Picker) Pick(ctx context.Context, initial string) (path string, picked bool, err error) {
	if !p.Available() {
		return "", false, errors.New("folderpicker: no folder picker on " + p.goos)
	}
	if p.goos == "windows" {
		return p.pickWindows(ctx, initial)
	}
	stdout, stderr, err := p.run(ctx, "osascript",
		"-e", "on run argv",
		"-e", "POSIX path of (choose folder default location (POSIX file (item 1 of argv)))",
		"-e", "end run",
		initial)
	if err != nil {
		// Cancelar el diálogo de AppleScript sale con el error -128.
		if strings.Contains(stderr, "(-128)") {
			return "", false, nil
		}
		return "", false, errors.New("folderpicker: osascript: " + strings.TrimSpace(stderr) + ": " + err.Error())
	}
	// osascript termina la salida con un salto de línea; un nombre de carpeta
	// puede contener otros, que se conservan.
	path = strings.TrimSuffix(stdout, "\n")
	if len(path) > 1 {
		path = strings.TrimSuffix(path, "/")
	}
	if path == "" {
		return "", false, errors.New("folderpicker: osascript returned no path")
	}
	return path, true, nil
}

func execRun(ctx context.Context, name string, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	return out.String(), errb.String(), err
}

// windowsScript abre FolderBrowserDialog. La carpeta inicial viaja en base64
// dentro de la línea de comandos y se decodifica en PowerShell, así ninguna
// comilla ni carácter especial del nombre puede alterar el script. Si la
// persona cancela, no imprime nada.
const windowsScript = `[Console]::OutputEncoding = [Text.Encoding]::UTF8; ` +
	`Add-Type -AssemblyName System.Windows.Forms; ` +
	`$d = New-Object System.Windows.Forms.FolderBrowserDialog; ` +
	`$d.SelectedPath = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s')); ` +
	`if ($d.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Out.Write($d.SelectedPath) }`

func (p *Picker) pickWindows(ctx context.Context, initial string) (string, bool, error) {
	encoded := base64.StdEncoding.EncodeToString([]byte(initial))
	stdout, stderr, err := p.run(ctx, "powershell.exe",
		"-NoProfile", "-NonInteractive", "-STA",
		"-Command", strings.Replace(windowsScript, "%s", encoded, 1))
	if err != nil {
		return "", false, errors.New("folderpicker: powershell: " + strings.TrimSpace(stderr) + ": " + err.Error())
	}
	path := strings.TrimRight(stdout, "\r\n")
	if path == "" {
		return "", false, nil // cancelled
	}
	return path, true, nil
}
