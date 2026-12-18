package tests

import (
	"context"
	"fmt"
	"github.com/dduyn/sparck/internal/library"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

// reconfigured returns the configuration of the library opened by tempLibrary
// with the given sources.
func configWith(t *testing.T, sources ...library.SourceConfig) library.Config {
	t.Helper()
	return library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: sources,
	}
}

func TestReconfigureRejectsAnInvalidConfigurationAndChangesNothing(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# Alpha\n\nzafiro\n")
	mustIndex(t, lib)

	bad := configWith(t, library.SourceConfig{Name: "s", Path: filepath.Join(dir, "missing")})
	if _, err := lib.Reconfigure(context.Background(), bad); err == nil {
		t.Fatal("Reconfigure: want an error for a source folder that does not exist")
	}

	res, err := lib.Search(context.Background(), "zafiro")
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(res); len(got) != 1 || got[0] != "s:a.md" {
		t.Fatalf("after a rejected Reconfigure the index changed: %v", got)
	}
}

func TestReconfigureAddsASourceAndIndexesItsDocuments(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# Alpha\n\nzafiro\n")
	mustIndex(t, lib)
	other := t.TempDir()
	writeFile(t, other, "b.md", "# Beta\n\nzafiro\n")

	cfg := configWith(t,
		library.SourceConfig{Name: "s", Path: dir},
		library.SourceConfig{Name: "t", Path: other})
	rep, err := lib.Reconfigure(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Reconfigure: %v", err)
	}
	if rep.Added != 1 || rep.Unchanged != 1 {
		t.Fatalf("report = %+v, want 1 added and 1 unchanged", rep)
	}
	res, err := lib.Search(context.Background(), "zafiro")
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(res); len(got) != 2 || got[0] != "s:a.md" || got[1] != "t:b.md" {
		t.Fatalf("search after adding a source: %v", got)
	}
	ov, err := lib.Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Sources) != 2 {
		t.Fatalf("overview lists %d sources, want 2", len(ov.Sources))
	}
}

func TestReconfigureRemovingASourceDropsItsDocumentsChunksAndLinks(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# Alpha\n\nzafiro [b](b.md)\n")
	writeFile(t, dir, "b.md", "# Beta\n\nzafiro\n")
	other := t.TempDir()
	writeFile(t, other, "c.md", "# Gamma\n\nzafiro\n")
	cfg := configWith(t,
		library.SourceConfig{Name: "s", Path: dir},
		library.SourceConfig{Name: "t", Path: other})
	if _, err := lib.Reconfigure(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	before, _ := lib.Status(context.Background())

	rep, err := lib.Reconfigure(context.Background(), configWith(t, library.SourceConfig{Name: "t", Path: other}))
	if err != nil {
		t.Fatalf("Reconfigure: %v", err)
	}
	if rep.Deleted != 2 {
		t.Fatalf("report = %+v, want 2 deleted", rep)
	}
	res, _ := lib.Search(context.Background(), "zafiro")
	if got := paths(res); len(got) != 1 || got[0] != "t:c.md" {
		t.Fatalf("search after removing a source: %v", got)
	}
	if _, err := lib.Doc(context.Background(), "s", "a.md"); err == nil {
		t.Fatal("Doc of a removed source: want ErrNotFound")
	}
	after, _ := lib.Status(context.Background())
	if after.Documents != 1 || after.Chunks >= before.Chunks {
		t.Fatalf("status before %+v, after %+v: the removed source's documents and chunks should be gone", before, after)
	}
}

func speckitConfig(t *testing.T) library.Config {
	t.Helper()
	src, _ := filepath.Abs(filepath.Join("testdata", "speckit"))
	return configWith(t, library.SourceConfig{Name: "kit", Path: src})
}

func TestReconfigureChangingTheModelInvalidatesOldVectorsAndKeepsTextSearchWorking(t *testing.T) {
	v1 := newFake("fake-v1")
	lib := openSemantic(t, "speckit", v1)
	waitEmbeddings(t, lib)
	if got := searchPaths(t, lib, "dinero"); !reflect.DeepEqual(got, []string{facturacion}) {
		t.Fatalf("semantic search before: %v", got)
	}
	chunks := status(t, lib).Chunks

	v2 := newFake("fake-v2")
	v2.gate = make(chan struct{})
	if _, err := lib.Reconfigure(context.Background(), speckitConfig(t), library.WithEmbedder(v2)); err != nil {
		t.Fatalf("Reconfigure: %v", err)
	}
	select {
	case <-v2.entered: // the new provider is the one being asked now
	case <-time.After(5 * time.Second):
		t.Fatal("the new provider was never asked for embeddings")
	}

	// While v2 is still computing: text search works and the old vectors are not used.
	if res, err := lib.Search(context.Background(), "zafiro"); err != nil || len(res) == 0 {
		t.Fatalf("text search while recomputing: %d results, err %v", len(res), err)
	}
	if got := searchPaths(t, lib, "dinero"); len(got) != 0 {
		t.Errorf("v1's vectors must not answer once the model changed: %v", got)
	}
	if st := status(t, lib).Embeddings; st.Model != "fake-v2" || st.Embedded != 0 {
		t.Errorf("status while recomputing = %+v", st)
	}

	close(v2.gate)
	waitEmbeddings(t, lib)
	st := status(t, lib).Embeddings
	if st.Model != "fake-v2" || st.Embedded != chunks || st.Pending != 0 {
		t.Errorf("status after recomputing = %+v, want %d embedded", st, chunks)
	}
	if got := searchPaths(t, lib, "dinero"); !reflect.DeepEqual(got, []string{facturacion}) {
		t.Errorf("semantic search with the new model: %v", got)
	}
}

func TestReconfigureCanSwitchSemanticSearchOff(t *testing.T) {
	lib := openSemantic(t, "speckit", newFake("fake-v1"))
	waitEmbeddings(t, lib)

	cfg := speckitConfig(t)
	cfg.Embeddings.Provider = "none"
	if _, err := lib.Reconfigure(context.Background(), cfg); err != nil {
		t.Fatalf("Reconfigure: %v", err)
	}
	if status(t, lib).Embeddings.Enabled {
		t.Error("embeddings still enabled after switching the provider to none")
	}
	if got := searchPaths(t, lib, "dinero"); len(got) != 0 {
		t.Errorf("semantic results without a provider: %v", got)
	}
	if got := searchPaths(t, lib, "zafiro"); len(got) == 0 {
		t.Error("text search stopped working")
	}
}

func TestReconfigureMakesWatchFollowNewSourcesAndLeaveRemovedOnes(t *testing.T) {
	lib, dir := watching(t, map[string]string{"a.md": "# A\n\nzanahoria\n"})
	other := t.TempDir()

	cfg := configWith(t,
		library.SourceConfig{Name: "s", Path: dir},
		library.SourceConfig{Name: "t", Path: other})
	if _, err := lib.Reconfigure(context.Background(), cfg); err != nil {
		t.Fatalf("Reconfigure: %v", err)
	}
	writeFile(t, other, "n.md", "# N\n\nberenjena\n")
	eventually(t, lib, "berenjena", []string{"t:n.md"})

	// Dropping "s": its folder is no longer watched.
	if _, err := lib.Reconfigure(context.Background(), configWith(t, library.SourceConfig{Name: "t", Path: other})); err != nil {
		t.Fatalf("Reconfigure: %v", err)
	}
	writeFile(t, dir, "late.md", "# Late\n\ncalabacin\n")
	time.Sleep(900 * time.Millisecond) // longer than the debounce
	if got := searchPaths(t, lib, "calabacin"); len(got) != 0 {
		t.Fatalf("a removed source was still watched: %v", got)
	}
	writeFile(t, other, "m.md", "# M\n\nremolacha\n")
	eventually(t, lib, "remolacha", []string{"t:m.md"})
}

func TestReconfigureIsSerializedWithRunningIndexes(t *testing.T) {
	lib, dir := tempLibrary(t)
	for i := 0; i < 20; i++ {
		writeFile(t, dir, fmt.Sprintf("d%02d.md", i), fmt.Sprintf("# D%d\n\nzafiro\n", i))
	}
	other := t.TempDir()
	writeFile(t, other, "o.md", "# O\n\nzafiro\n")
	both := configWith(t,
		library.SourceConfig{Name: "s", Path: dir},
		library.SourceConfig{Name: "t", Path: other})
	only := configWith(t, library.SourceConfig{Name: "s", Path: dir})

	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				if _, err := lib.Index(context.Background()); err != nil {
					errs <- fmt.Errorf("Index: %w", err)
				}
			}
		}()
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				cfg := only
				if (i+j)%2 == 0 {
					cfg = both
				}
				if _, err := lib.Reconfigure(context.Background(), cfg); err != nil {
					errs <- fmt.Errorf("Reconfigure: %w", err)
				}
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}

	// The index ends up consistent with the last configuration applied.
	rep, err := lib.Reconfigure(context.Background(), both)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Added+rep.Modified+rep.Deleted > 1 {
		t.Errorf("report after settling = %+v", rep)
	}
	if got := searchPaths(t, lib, "zafiro"); len(got) != 21 {
		t.Errorf("%d documents found, want 21", len(got))
	}
}
