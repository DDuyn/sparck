package tests

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DDuyn-ENC/library/internal/library"
)

// watching opens a temp library over an editable folder, indexes it and starts
// the watcher. The watcher stops when the test ends.
func watching(t *testing.T, seed map[string]string) (*library.Library, string) {
	t.Helper()
	lib, dir := tempLibrary(t)
	for name, content := range seed {
		writeFile(t, dir, name, content)
	}
	mustIndex(t, lib)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := lib.Watch(ctx); err != nil {
		t.Fatalf("Watch: %v", err)
	}
	return lib, dir
}

// eventually polls until the search for q returns exactly want.
func eventually(t *testing.T, lib *library.Library, q string, want []string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var got []string
	for time.Now().Before(deadline) {
		got = searchPaths(t, lib, q)
		if reflect.DeepEqual(got, want) || (len(got) == 0 && len(want) == 0) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("Search(%q) = %v, want %v", q, got, want)
}

func TestWatchIndexesCreatedModifiedAndDeletedFiles(t *testing.T) {
	lib, dir := watching(t, map[string]string{"a.md": "# A\n\nzanahoria\n"})

	writeFile(t, dir, "b.md", "# B\n\nberenjena\n")
	eventually(t, lib, "berenjena", []string{"s:b.md"})

	writeFile(t, dir, "a.md", "# A\n\ncalabacin\n")
	eventually(t, lib, "calabacin", []string{"s:a.md"})
	eventually(t, lib, "zanahoria", nil)

	if err := removeFile(dir, "b.md"); err != nil {
		t.Fatal(err)
	}
	eventually(t, lib, "berenjena", nil)
}

func TestWatchPicksUpFilesInNewNestedFolders(t *testing.T) {
	lib, dir := watching(t, map[string]string{"a.md": "# A\n"})

	writeFile(t, dir, "new/deep/c.md", "# C\n\npimiento\n")
	eventually(t, lib, "pimiento", []string{"s:new/deep/c.md"})

	// A file created later inside that new folder is also seen.
	writeFile(t, dir, "new/deep/d.md", "# D\n\nalcachofa\n")
	eventually(t, lib, "alcachofa", []string{"s:new/deep/d.md"})
}

func TestWatchIgnoresExcludedAndNonMarkdownFiles(t *testing.T) {
	lib, dir := watching(t, map[string]string{"a.md": "# A\n"})

	writeFile(t, dir, "node_modules/x/readme.md", "# X\n\nrabano\n")
	writeFile(t, dir, "notes.txt", "rabano\n")
	writeFile(t, dir, "ok.md", "# Ok\n\nlechuga\n")
	eventually(t, lib, "lechuga", []string{"s:ok.md"})

	if got := searchPaths(t, lib, "rabano"); len(got) != 0 {
		t.Fatalf("excluded or non-markdown files were indexed: %v", got)
	}
}

func TestWatchGroupsABurstOfChangesIntoOneIndexing(t *testing.T) {
	lib, dir := watching(t, map[string]string{"a.md": "# A\n"})

	for _, n := range []string{"1", "2", "3", "4", "5"} {
		writeFile(t, dir, "burst"+n+".md", "# Burst\n\nremolacha\n")
	}
	eventually(t, lib, "remolacha", []string{"s:burst1.md", "s:burst2.md", "s:burst3.md", "s:burst4.md", "s:burst5.md"})
}

func TestWatchStopsWhenTheContextIsCancelled(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# A\n")
	mustIndex(t, lib)
	ctx, cancel := context.WithCancel(context.Background())
	if err := lib.Watch(ctx); err != nil {
		t.Fatal(err)
	}
	cancel()
	time.Sleep(100 * time.Millisecond)

	writeFile(t, dir, "late.md", "# Late\n\nnabo\n")
	time.Sleep(900 * time.Millisecond) // longer than the debounce
	if got := searchPaths(t, lib, "nabo"); len(got) != 0 {
		t.Fatalf("a cancelled watcher kept indexing: %v", got)
	}
}

func TestWatchFailsWhenASourceFolderDisappears(t *testing.T) {
	lib, dir := tempLibrary(t)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := lib.Watch(context.Background()); err == nil {
		t.Fatal("Watch on a missing source folder returned nil")
	}
}

func TestStatusShowsTheLastIndexingIncludingTheWatchersWarnings(t *testing.T) {
	lib, dir := watching(t, map[string]string{"a.md": "# A\n"})
	first := status(t, lib).LastIndex
	if first.At.IsZero() || first.Report.Added != 1 || first.Error != "" {
		t.Fatalf("LastIndex after the first Index = %+v, want 1 added and a time", first)
	}

	if err := os.WriteFile(filepath.Join(dir, "broken.md"), []byte{0xff, 0xfe, 0x00}, 0o644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		last := status(t, lib).LastIndex
		if last.At.After(first.At) {
			if len(last.Report.Warnings) != 1 || !strings.Contains(last.Report.Warnings[0], "broken.md") {
				t.Fatalf("LastIndex after the watcher reindexed = %+v, want a warning about broken.md", last)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the watcher's reindexing never showed up in Status")
}
