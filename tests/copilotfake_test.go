package tests

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeCopilotDir, when set, turns the test binary into the fake «copilot»
// program: it speaks the runtime's JSON-RPC over stdio.
const fakeCopilotDir = "SPARCK_TEST_FAKE_COPILOT"

func TestMain(m *testing.M) {
	if dir := os.Getenv(fakeCopilotDir); dir != "" {
		runFakeCopilot(dir)
		return
	}
	os.Exit(m.Run())
}

// copilotScript is how the fake program behaves.
type copilotScript struct {
	SignedOut   bool
	Models      []string
	Chunks      []string // the answer, piece by piece
	CreateError string   // session.create fails with this message
	ErrorType   string   // after the chunks, the session fails with this type
	Dies        bool     // after the chunks, the program exits
	Hangs       bool     // after the chunks, nothing else happens
	Legacy      bool     // it does not know session.sendAndWait
}

type copilotCall struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Args   []string        `json:"args"`
	Dir    string          `json:"dir"`
}

type fakeCopilot struct {
	t   *testing.T
	dir string
}

// newFakeCopilot leaves a program called «copilot» as the only one in the PATH.
func newFakeCopilot(t *testing.T, script copilotScript) *fakeCopilot {
	t.Helper()
	dir := t.TempDir()
	raw, err := json.Marshal(script)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "script.json", string(raw))
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, filepath.Join(dir, "copilot")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("COPILOT_CLI_PATH", "")
	t.Setenv(fakeCopilotDir, dir)
	return &fakeCopilot{t: t, dir: dir}
}

func (f *fakeCopilot) calls(method string) []copilotCall {
	f.t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.dir, "calls.jsonl"))
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	var out []copilotCall
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var c copilotCall
		if json.Unmarshal([]byte(line), &c) == nil && c.Method == method {
			out = append(out, c)
		}
	}
	return out
}

// running says whether any fake program outlives the request. A killed process
// takes a moment to go.
func (f *fakeCopilot) running() bool {
	f.t.Helper()
	pids, _ := filepath.Glob(filepath.Join(f.dir, "pid-*"))
	alive := func() bool {
		for _, p := range pids {
			pid, _ := strconv.Atoi(strings.TrimPrefix(filepath.Base(p), "pid-"))
			if processAlive(pid) {
				return true
			}
		}
		return false
	}
	for deadline := time.Now().Add(2 * time.Second); alive(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			return true
		}
	}
	return false
}

func runFakeCopilot(dir string) {
	var script copilotScript
	raw, _ := os.ReadFile(filepath.Join(dir, "script.json"))
	_ = json.Unmarshal(raw, &script)
	_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("pid-%d", os.Getpid())), nil, 0o600)
	log, err := os.OpenFile(filepath.Join(dir, "calls.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		panic(err)
	}
	wd, _ := os.Getwd()
	send := func(v any) {
		b, _ := json.Marshal(v)
		fmt.Printf("Content-Length: %d\r\n\r\n%s", len(b), b)
	}
	in := bufio.NewReader(os.Stdin)
	for {
		size := 0
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSpace(line)
			if line == "" {
				break
			}
			if n, ok := strings.CutPrefix(line, "Content-Length:"); ok {
				size, _ = strconv.Atoi(strings.TrimSpace(n))
			}
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(in, body); err != nil {
			return
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(body, &req)
		_ = json.NewEncoder(log).Encode(copilotCall{Method: req.Method, Params: req.Params, Args: os.Args[1:], Dir: wd})
		if len(req.ID) == 0 {
			continue
		}
		reply := func(result any) {
			send(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
		}
		fail := func(code int, message string) {
			send(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": code, "message": message}})
		}
		var p struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.Unmarshal(req.Params, &p)
		switch req.Method {
		case "connect":
			reply(map[string]any{"ok": true, "protocolVersion": 4, "version": "fake"})
		case "auth.getStatus":
			reply(map[string]any{"isAuthenticated": !script.SignedOut})
		case "models.list":
			models := []map[string]any{}
			for _, m := range script.Models {
				models = append(models, map[string]any{"id": m, "name": m, "capabilities": map[string]any{}})
			}
			reply(map[string]any{"models": models})
		case "session.create":
			if script.CreateError != "" {
				fail(-32603, script.CreateError)
				continue
			}
			reply(map[string]any{"sessionId": p.SessionID, "workspacePath": ""})
		case "session.sendAndWait", "session.send":
			waits := req.Method == "session.sendAndWait"
			if waits && script.Legacy {
				fail(-32601, "Unhandled method session.sendAndWait")
				continue
			}
			if !waits {
				reply(map[string]any{"messageId": "m1"})
			}
			n := 0
			event := func(kind string, data map[string]any) {
				n++
				send(map[string]any{"jsonrpc": "2.0", "method": "session.event", "params": map[string]any{"sessionId": p.SessionID,
					"event": map[string]any{"id": fmt.Sprint("e", n), "timestamp": time.Now().Format(time.RFC3339), "parentId": nil, "type": kind, "data": data}}})
			}
			event("user.message", map[string]any{"messageId": "m1", "content": ""})
			for _, c := range script.Chunks {
				event("assistant.message_delta", map[string]any{"messageId": "a1", "deltaContent": c})
			}
			switch {
			case script.Dies:
				os.Exit(3)
			case script.Hangs:
			case script.ErrorType != "":
				event("session.error", map[string]any{"errorType": script.ErrorType, "message": "secret provider detail"})
				if waits {
					send(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32603, "message": "secret provider detail", "data": map[string]any{"completionEventId": fmt.Sprint("e", n)}}})
				}
			default:
				event("assistant.message", map[string]any{"messageId": "a1", "content": strings.Join(script.Chunks, "")})
				event("session.idle", map[string]any{})
				if waits {
					reply(map[string]any{"messageId": "m1", "aborted": false, "completionEventId": fmt.Sprint("e", n)})
				}
			}
		case "session.delete":
			reply(map[string]any{"success": true})
		default:
			reply(map[string]any{})
		}
	}
}
