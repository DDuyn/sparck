package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func openWithCredentials(t *testing.T, creds string, emb library.EmbeddingsConfig) (*library.Library, error) {
	t.Helper()
	src, _ := filepath.Abs(filepath.Join("testdata", "speckit"))
	lib, err := library.Open(library.Config{
		Index:      library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources:    []library.SourceConfig{{Name: "kit", Path: src}},
		Embeddings: emb,
	}, library.WithCredentialsFile(creds))
	if err == nil {
		t.Cleanup(func() { lib.Close() })
	}
	return lib, err
}

func TestSavedCredentialIsSentAsTheProviderKeyAndStaysOutOfTheYAML(t *testing.T) {
	creds := filepath.Join(t.TempDir(), "user", "credentials.json")
	api := openaiAPI(t)
	emb := library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL, Model: "m", APIKeyRef: "embeddings"}
	lib, err := openWithCredentials(t, creds, library.EmbeddingsConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.SaveCredential("embeddings", "ghp_secretvalue1234"); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(creds)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("credentials mode = %v, want 0600", info.Mode().Perm())
	}
	cfg := lib.Config()
	cfg.Embeddings = emb
	if _, err := lib.Reconfigure(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	waitEmbeddings(t, lib)
	_, auths, _ := api.requests()
	if len(auths) == 0 || auths[0] != "Bearer ghp_secretvalue1234" {
		t.Errorf("Authorization = %v, want the saved key", auths)
	}

	yamlPath := filepath.Join(t.TempDir(), "sparck.yaml")
	if err := library.SaveConfig(yamlPath, lib.Config()); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(yamlPath)
	if strings.Contains(string(raw), "ghp_secretvalue1234") || !strings.Contains(string(raw), "api_key_ref: embeddings") {
		t.Errorf("YAML should reference the credential by name only:\n%s", raw)
	}
}

func TestOnlyTheLastCharactersOfACredentialAreExposed(t *testing.T) {
	lib, _ := openWithCredentials(t, filepath.Join(t.TempDir(), "credentials.json"), library.EmbeddingsConfig{})
	if got := lib.CredentialHint("embeddings"); got != "" {
		t.Errorf("hint without a credential = %q", got)
	}
	if err := lib.SaveCredential("embeddings", "ghp_secretvalue1234"); err != nil {
		t.Fatal(err)
	}
	if got := lib.CredentialHint("embeddings"); got != "1234" {
		t.Errorf("hint = %q, want the last 4 characters", got)
	}
}

func TestEnvironmentVariableWinsOverTheSavedCredential(t *testing.T) {
	t.Setenv("TEST_EMBED_KEY", "from-env")
	creds := filepath.Join(t.TempDir(), "credentials.json")
	api := openaiAPI(t)
	lib, err := openWithCredentials(t, creds, library.EmbeddingsConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.SaveCredential("embeddings", "from-file"); err != nil {
		t.Fatal(err)
	}
	cfg := lib.Config()
	cfg.Embeddings = library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL, Model: "m", APIKeyEnv: "TEST_EMBED_KEY", APIKeyRef: "embeddings"}
	if _, err := lib.Reconfigure(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	waitEmbeddings(t, lib)
	if _, auths, _ := api.requests(); len(auths) == 0 || auths[0] != "Bearer from-env" {
		t.Errorf("Authorization = %v, want the environment key", auths)
	}
}

func TestMissingCredentialIsAnErrorThatNamesIt(t *testing.T) {
	creds := filepath.Join(t.TempDir(), "credentials.json")
	_, err := openWithCredentials(t, creds, library.EmbeddingsConfig{Provider: "openai", Endpoint: "http://x", Model: "m", APIKeyRef: "nope"})
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("error = %v, want one naming the credential", err)
	}
}

func TestReplacingTheSavedCredentialSwitchesTheKeyOnTheNextReconfigure(t *testing.T) {
	creds := filepath.Join(t.TempDir(), "credentials.json")
	api := openaiAPI(t)
	lib, err := openWithCredentials(t, creds, library.EmbeddingsConfig{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := lib.Config()
	cfg.Embeddings = library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL, Model: "m", APIKeyRef: "embeddings"}
	if err := lib.SaveCredential("embeddings", "old-key"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Reconfigure(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	waitEmbeddings(t, lib)
	if err := lib.SaveCredential("embeddings", "new-key"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Reconfigure(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Search(t.Context(), "dinero"); err != nil { // embeds the query with the live provider
		t.Fatal(err)
	}
	_, auths, _ := api.requests()
	if last := auths[len(auths)-1]; last != "Bearer new-key" {
		t.Errorf("last Authorization = %q, want the replaced key", last)
	}
}

func TestEmbeddingsKeyReportsWhereTheKeyComesFromWithoutExposingIt(t *testing.T) {
	lib, _ := openWithCredentials(t, filepath.Join(t.TempDir(), "credentials.json"), library.EmbeddingsConfig{})
	cfg := library.EmbeddingsConfig{Provider: "openai", APIKeyRef: "embeddings", APIKeyEnv: "TEST_EMBED_KEY_STATE"}
	if got := lib.EmbeddingsKey(cfg, ""); got.Source != library.KeyNone || got.Saved || got.Hint != "" {
		t.Errorf("no key anywhere = %+v", got)
	}
	if err := lib.SaveCredential("embeddings", "ghp_secretvalue1234"); err != nil {
		t.Fatal(err)
	}
	if got := lib.EmbeddingsKey(cfg, ""); got.Source != library.KeyFromSaved || !got.Saved || got.Hint != "1234" {
		t.Errorf("saved = %+v", got)
	}
	if got := lib.EmbeddingsKey(cfg, "typed-key"); got.Source != library.KeyFromTyped {
		t.Errorf("typed should win over saved: %+v", got)
	}
	t.Setenv("TEST_EMBED_KEY_STATE", "from-env")
	if got := lib.EmbeddingsKey(cfg, "typed-key"); got.Source != library.KeyFromEnv {
		t.Errorf("env should win over typed: %+v", got)
	}
}
