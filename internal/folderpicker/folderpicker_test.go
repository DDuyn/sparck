package folderpicker

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeRun records the command it is given and returns a canned result.
type fakeRun struct {
	stdout, stderr string
	err            error
	name           string
	args           []string
}

func (f *fakeRun) run(_ context.Context, name string, args ...string) (string, string, error) {
	f.name, f.args = name, args
	return f.stdout, f.stderr, f.err
}

func TestDarwinPickLaunchesOsascriptAndReadsThePath(t *testing.T) {
	cases := []struct {
		name      string
		run       fakeRun
		wantPath  string
		wantPick  bool
		wantError bool
	}{
		{"plain path", fakeRun{stdout: "/Users/me/docs/\n"}, "/Users/me/docs", true, false},
		{"path with a newline in its name", fakeRun{stdout: "/Users/me/a\nb/\n"}, "/Users/me/a\nb", true, false},
		{"root keeps its slash", fakeRun{stdout: "/\n"}, "/", true, false},
		{"cancel", fakeRun{stderr: "execution error: User canceled. (-128)\n", err: errors.New("exit status 1")}, "", false, false},
		{"failure", fakeRun{stderr: "boom", err: errors.New("exit status 1")}, "", false, true},
		{"empty output", fakeRun{}, "", false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := c.run
			p := newPicker("darwin", f.run)
			path, picked, err := p.Pick(t.Context(), "/start/here")
			if path != c.wantPath || picked != c.wantPick || (err != nil) != c.wantError {
				t.Errorf("got (%q, %v, %v), want (%q, %v, error=%v)", path, picked, err, c.wantPath, c.wantPick, c.wantError)
			}
		})
	}
}

func TestDarwinPickPassesTheInitialFolderAsAnArgumentNotInScript(t *testing.T) {
	f := &fakeRun{stdout: "/x/\n"}
	p := newPicker("darwin", f.run)
	initial := `/tmp/it's "quoted"`
	if _, _, err := p.Pick(t.Context(), initial); err != nil {
		t.Fatal(err)
	}
	if f.name != "osascript" {
		t.Errorf("command %q, want osascript", f.name)
	}
	if got := f.args[len(f.args)-1]; got != initial {
		t.Errorf("last argument %q, want the initial folder", got)
	}
	for _, a := range f.args[:len(f.args)-1] {
		if a != "-e" && !strings.Contains(a, "choose folder") && !strings.Contains(a, "argv") && !strings.Contains(a, "end run") {
			t.Errorf("unexpected script fragment %q", a)
		}
		if strings.Contains(a, initial) {
			t.Errorf("initial folder interpolated into the script: %q", a)
		}
	}
}

func TestAvailableDependsOnTheSystem(t *testing.T) {
	run := (&fakeRun{}).run
	if !newPicker("darwin", run).Available() {
		t.Error("darwin: want available")
	}
	if !newPicker("windows", run).Available() {
		t.Error("windows: want always available")
	}
	for _, goos := range []string{"linux", "plan9"} {
		if newPicker(goos, run).Available() {
			t.Errorf("%s: not supported yet, want unavailable", goos)
		}
	}
}

func TestUnavailablePickerRefusesToPick(t *testing.T) {
	f := &fakeRun{}
	_, picked, err := newPicker("linux", f.run).Pick(t.Context(), "/")
	if picked || err == nil || f.name != "" {
		t.Errorf("got picked=%v err=%v ran=%q; want an error and no command", picked, err, f.name)
	}
}

func TestWindowsPickLaunchesPowerShellInSTAAndReadsThePath(t *testing.T) {
	cases := []struct {
		name      string
		run       fakeRun
		wantPath  string
		wantPick  bool
		wantError bool
	}{
		{"plain path", fakeRun{stdout: "C:\\Users\\me\\docs\r\n"}, "C:\\Users\\me\\docs", true, false},
		{"unc path", fakeRun{stdout: "\\\\server\\share\r\n"}, "\\\\server\\share", true, false},
		{"drive root", fakeRun{stdout: "C:\\\r\n"}, "C:\\", true, false},
		{"cancel prints nothing", fakeRun{}, "", false, false},
		{"cancel prints a blank line", fakeRun{stdout: "\r\n"}, "", false, false},
		{"failure", fakeRun{stderr: "boom", err: errors.New("exit status 1")}, "", false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := c.run
			p := newPicker("windows", f.run)
			path, picked, err := p.Pick(t.Context(), `C:\start`)
			if path != c.wantPath || picked != c.wantPick || (err != nil) != c.wantError {
				t.Errorf("got (%q, %v, %v), want (%q, %v, error=%v)", path, picked, err, c.wantPath, c.wantPick, c.wantError)
			}
		})
	}
}

func TestWindowsPickCommandUsesSTAAndKeepsTheInitialFolderOutOfTheScript(t *testing.T) {
	f := &fakeRun{stdout: "C:\\x\r\n"}
	initial := `C:\it's "quoted" ‘smart’ $(calc)`
	if _, _, err := newPicker("windows", f.run).Pick(t.Context(), initial); err != nil {
		t.Fatal(err)
	}
	if f.name != "powershell.exe" {
		t.Errorf("command %q, want powershell.exe", f.name)
	}
	all := strings.Join(f.args, " ")
	for _, want := range []string{"-STA", "-NoProfile", "FolderBrowserDialog"} {
		if !strings.Contains(all, want) {
			t.Errorf("arguments lack %q: %q", want, all)
		}
	}
	if strings.Contains(all, initial) || strings.Contains(all, "calc") {
		t.Errorf("initial folder interpolated into the command: %q", all)
	}
}
