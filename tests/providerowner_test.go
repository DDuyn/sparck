package tests

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

// breakVectorDeletes makes every DELETE on the embeddings table fail, so that
// switching the Provider off (which drops all vectors) fails halfway.
func breakVectorDeletes(t *testing.T, indexPath string) {
	t.Helper()
	db, err := sql.Open("sqlite", indexPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TRIGGER no_delete BEFORE DELETE ON embeddings BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
}

func TestAFailedProviderSwitchKeepsSearchAndStatusOnThePreviousProvider(t *testing.T) {
	api := ollamaAPI(t)
	lib, err := openProvider(t, library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "nomic"})
	if err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib)
	waitEmbeddings(t, lib)
	breakVectorDeletes(t, lib.Config().Index.Path)

	off := lib.Config()
	off.Embeddings = library.EmbeddingsConfig{Provider: "none"}
	if _, err := lib.Reconfigure(t.Context(), off); err == nil {
		t.Fatal("switching the provider off should fail when the vectors cannot be dropped")
	}

	before, _, _ := api.requests()
	if got := searchPaths(t, lib, "dinero"); len(got) == 0 {
		t.Error("semantic search stopped working after the failed switch")
	}
	after, _, _ := api.requests()
	if len(after) != len(before)+1 {
		t.Errorf("the query was not embedded with the previous provider (%d -> %d requests)", len(before), len(after))
	}
	es := status(t, lib).Embeddings
	if !es.Enabled || es.Model != "nomic" || es.Provider != "ollama" {
		t.Errorf("status = %+v, want the previous provider (ollama, nomic)", es)
	}
}

func TestChangingTheValueOfTheKeyVariableRebuildsTheProviderOnTheNextApply(t *testing.T) {
	api := openaiAPI(t)
	t.Setenv("OWNER_KEY", "key-one")
	lib, err := openProvider(t, library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL, Model: "m", APIKeyEnv: "OWNER_KEY"})
	if err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib)
	waitEmbeddings(t, lib)

	t.Setenv("OWNER_KEY", "key-two")
	if _, err := lib.Reconfigure(t.Context(), lib.Config()); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Search(t.Context(), "dinero"); err != nil {
		t.Fatal(err)
	}
	_, auths, _ := api.requests()
	if last := auths[len(auths)-1]; last != "Bearer key-two" {
		t.Errorf("last Authorization = %q, want the new value of the variable", last)
	}
}

func TestApplyingTheSameConfigurationKeepsTheQueueAndTheVectors(t *testing.T) {
	api := openaiAPI(t)
	t.Setenv("OWNER_KEY", "key-one")
	lib, err := openProvider(t, library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL, Model: "m", APIKeyEnv: "OWNER_KEY"})
	if err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib)
	waitEmbeddings(t, lib)
	want := status(t, lib).Embeddings
	paths, _, _ := api.requests()

	if _, err := lib.Reconfigure(t.Context(), lib.Config()); err != nil {
		t.Fatal(err)
	}
	waitEmbeddings(t, lib)
	got := status(t, lib).Embeddings
	if got.Embedded != want.Embedded || got.Pending != 0 || got.Embedded == 0 {
		t.Errorf("status after = %+v, before = %+v: vectors were discarded", got, want)
	}
	if again, _, _ := api.requests(); len(again) != len(paths) {
		t.Errorf("requests went from %d to %d: the queue recomputed vectors", len(paths), len(again))
	}
}

func TestAnInjectedProviderStillReplacesTheConfiguredOneOnReconfigure(t *testing.T) {
	lib := openSemantic(t, "speckit", newFake("fake-v1"))
	waitEmbeddings(t, lib)
	v2 := newFake("fake-v2")
	if _, err := lib.Reconfigure(t.Context(), lib.Config(), library.WithEmbedder(v2)); err != nil {
		t.Fatal(err)
	}
	waitEmbeddings(t, lib)
	if m := status(t, lib).Embeddings.Model; !strings.HasSuffix(m, "v2") {
		t.Errorf("model = %q, want the injected one", m)
	}
}
