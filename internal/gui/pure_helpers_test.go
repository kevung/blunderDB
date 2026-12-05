package gui

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// --- CollectImportableFiles ------------------------------------------------

func TestCollectImportableFiles(t *testing.T) {
	a := NewApp(nil)
	dir := t.TempDir()

	files := []string{
		"position.txt",
		"match.xg",
		"match.xgp",
		"match.sgf",
		"match.mat",
		"match.bgf",
		"ignored.pdf",
		"ignored",  // no extension
		"UPPER.XG", // the extension match ignores case
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0644); err != nil {
			t.Fatalf("write %s: %v", f, err)
		}
	}
	// Nested subdirectory: CollectImportableFiles walks recursively.
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sub, "nested.txt"), []byte("x"), 0644); err != nil {
		t.Fatalf("write nested file: %v", err)
	}

	got, err := a.CollectImportableFiles(dir)
	if err != nil {
		t.Fatalf("CollectImportableFiles: %v", err)
	}

	var gotNames []string
	for _, p := range got {
		gotNames = append(gotNames, filepath.Base(p))
	}
	sort.Strings(gotNames)

	want := []string{"UPPER.XG", "match.bgf", "match.mat", "match.sgf", "match.xg", "match.xgp", "nested.txt", "position.txt"}
	if len(gotNames) != len(want) {
		t.Fatalf("CollectImportableFiles returned %v, want %v", gotNames, want)
	}
	for i := range want {
		if gotNames[i] != want[i] {
			t.Errorf("CollectImportableFiles()[%d] = %q, want %q (full: %v)", i, gotNames[i], want[i], gotNames)
		}
	}
}

func TestCollectImportableFilesOnMissingDirectory(t *testing.T) {
	a := NewApp(nil)
	// Walk reports a missing root to the callback, which swallows every
	// error, so the result is (nil, nil), not "directory does not exist".
	dir := t.TempDir()
	missing := filepath.Join(dir, "does-not-exist")
	got, err := a.CollectImportableFiles(missing)
	if err != nil {
		t.Errorf("CollectImportableFiles(missing dir) error = %v, want nil (the per-entry error is swallowed)", err)
	}
	if len(got) != 0 {
		t.Errorf("CollectImportableFiles(missing dir) = %v, want empty", got)
	}
}

// --- ReadFileContent --------------------------------------------------------

func TestReadFileContent(t *testing.T) {
	a := NewApp(nil)
	dir := t.TempDir()
	file := filepath.Join(dir, "position.txt")
	content := "some position text\nwith multiple lines\n"
	if err := os.WriteFile(file, []byte(content), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	resp, err := a.ReadFileContent(file)
	if err != nil {
		t.Fatalf("ReadFileContent: %v", err)
	}
	if resp.FilePath != file {
		t.Errorf("FilePath = %q, want %q", resp.FilePath, file)
	}
	if resp.Content != content {
		t.Errorf("Content = %q, want %q", resp.Content, content)
	}
	if resp.Error != "" {
		t.Errorf("Error = %q, want empty", resp.Error)
	}
}

func TestReadFileContentMissingFile(t *testing.T) {
	a := NewApp(nil)
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.txt")

	resp, err := a.ReadFileContent(missing)
	if err == nil {
		t.Fatal("expected an error reading a missing file")
	}
	if resp.Error == "" {
		t.Error("expected FileDialogResponse.Error to be populated")
	}
	if resp.FilePath != missing {
		t.Errorf("FilePath = %q, want %q (kept even on error)", resp.FilePath, missing)
	}
}

// --- DeleteFile ---------------------------------------------------------

// DeleteFile removes only .db files, whatever the case of the extension.
func TestDeleteFile(t *testing.T) {
	cases := []struct {
		name    string
		create  bool
		wantErr bool
	}{
		{"database.db", true, false},
		{"database.DB", true, false},
		{"notes.txt", true, true},
		{"gone.db", false, true},
	}
	a := NewApp(nil)
	for _, c := range cases {
		file := filepath.Join(t.TempDir(), c.name)
		if c.create {
			if err := os.WriteFile(file, []byte("x"), 0644); err != nil {
				t.Fatalf("write file: %v", err)
			}
		}
		err := a.DeleteFile(file)
		if (err != nil) != c.wantErr {
			t.Errorf("DeleteFile(%s) err = %v, want error %v", c.name, err, c.wantErr)
		}
		_, statErr := os.Stat(file)
		if c.create && c.wantErr && statErr != nil {
			t.Errorf("%s should survive a rejected delete: stat err = %v", c.name, statErr)
		}
		if !c.wantErr && !os.IsNotExist(statErr) {
			t.Errorf("%s should be removed, stat err = %v", c.name, statErr)
		}
	}
}
