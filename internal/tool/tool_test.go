package tool

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNewEnv verifies workspace root initialization: canonicalizing a valid directory,
// rejecting an empty path, and rejecting a path that points to a regular file.
func TestNewEnv(t *testing.T) {
	dir := t.TempDir()
	env, err := NewEnv(dir)
	if err != nil {
		t.Fatalf("NewEnv(%q) unexpected error: %v", dir, err)
	}

	want, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	if env.WorkDir != want {
		t.Fatalf("WorkDir = %q, want %q", env.WorkDir, want)
	}

	if _, err := NewEnv(""); err == nil {
		t.Fatal("NewEnv(\"\") expected error, got nil")
	}

	filePath := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(filePath, []byte("hi"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := NewEnv(filePath); err == nil {
		t.Fatal("NewEnv(file) expected error, got nil")
	}
}

// TestEnvResolvePath verifies workspace path containment: allowing relative, absolute,
// non-existent nested, and intra-workspace symlink paths while rejecting empty paths,
// ".." traversal, outside absolute paths, and symlink escapes.
func TestEnvResolvePath(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	env, err := NewEnv(root)
	if err != nil {
		t.Fatalf("NewEnv: %v", err)
	}

	insideFile := filepath.Join(env.WorkDir, "sub", "a.txt")
	if err := os.MkdirAll(filepath.Dir(insideFile), 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(insideFile, []byte("ok"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	outsideFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Symlink inside workspace pointing outside.
	escapeLink := filepath.Join(env.WorkDir, "escape")
	if err := os.Symlink(outside, escapeLink); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	// Symlink inside workspace pointing inside.
	safeLink := filepath.Join(env.WorkDir, "safe")
	if err := os.Symlink(filepath.Join(env.WorkDir, "sub"), safeLink); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "dot resolves to root",
			input: ".",
			want:  env.WorkDir,
		},
		{
			name:  "relative existing file",
			input: filepath.Join("sub", "a.txt"),
			want:  insideFile,
		},
		{
			name:  "absolute inside workspace",
			input: insideFile,
			want:  insideFile,
		},
		{
			name:  "non-existent nested path inside workspace",
			input: filepath.Join("newdir", "nested", "file.go"),
			want:  filepath.Join(env.WorkDir, "newdir", "nested", "file.go"),
		},
		{
			name:  "symlink staying inside workspace",
			input: filepath.Join("safe", "a.txt"),
			want:  insideFile,
		},
		{
			name:    "empty path rejected",
			input:   "   ",
			wantErr: true,
		},
		{
			name:    "parent traversal rejected",
			input:   filepath.Join("..", filepath.Base(outside), "secret.txt"),
			wantErr: true,
		},
		{
			name:    "absolute outside path rejected",
			input:   outsideFile,
			wantErr: true,
		},
		{
			name:    "symlink escape to existing file rejected",
			input:   filepath.Join("escape", "secret.txt"),
			wantErr: true,
		},
		{
			name:    "symlink escape to non-existent file rejected",
			input:   filepath.Join("escape", "newdir", "newfile.txt"),
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := env.ResolvePath(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ResolvePath(%q) = %q, expected error", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolvePath(%q) unexpected error: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("ResolvePath(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

// TestIsBinaryData verifies binary detection across empty buffers, UTF-8 text,
// truncated trailing multi-byte UTF-8 runes, NUL bytes, and invalid UTF-8 sequences.
func TestIsBinaryData(t *testing.T) {
	tests := []struct {
		name   string
		sample []byte
		want   bool
	}{
		{
			name:   "empty buffer is text",
			sample: nil,
			want:   false,
		},
		{
			name:   "ascii text",
			sample: []byte("package tool\n\nfunc main() {}\n"),
			want:   false,
		},
		{
			name:   "valid multibyte utf8",
			sample: []byte("hello € 世界 🚀\n"),
			want:   false,
		},
		{
			name:   "truncated 3-byte utf8 rune at buffer boundary",
			sample: []byte("hello \xe2\x82"),
			want:   false,
		},
		{
			name:   "truncated 4-byte utf8 rune at buffer boundary",
			sample: []byte("hello \xf0\x9f\x9a"),
			want:   false,
		},
		{
			name:   "nul byte indicates binary",
			sample: []byte("ELF\x00\x01\x02"),
			want:   true,
		},
		{
			name:   "invalid utf8 bytes indicate binary",
			sample: []byte{0xff, 0xfe, 0x01, 0x02},
			want:   true,
		},
		{
			name:   "orphan continuation bytes indicate binary",
			sample: []byte{0x80, 0x80, 0x80},
			want:   true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isBinaryData(tc.sample); got != tc.want {
				t.Fatalf("isBinaryData(%q) = %v, want %v", tc.sample, got, tc.want)
			}
		})
	}
}

// TestReadFileTool verifies line-numbered reading, offset/limit pagination,
// directory and binary rejection, out-of-bounds offset errors, and byte-cap truncation.
func TestReadFileTool(t *testing.T) {
	dir := t.TempDir()
	env, err := NewEnv(dir)
	if err != nil {
		t.Fatalf("NewEnv: %v", err)
	}
	ctx := context.Background()

	// Create a 5-line file.
	samplePath := filepath.Join(env.WorkDir, "sample.txt")
	if err := os.WriteFile(samplePath, []byte("one\ntwo\nthree\nfour\nfive\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Empty file.
	if err := os.WriteFile(filepath.Join(env.WorkDir, "empty.txt"), nil, 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Binary file.
	if err := os.WriteFile(filepath.Join(env.WorkDir, "bin.dat"), []byte("ELF\x00\x01"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Huge single-line file (> 64 KiB).
	hugeLine := strings.Repeat("a", maxReadBytes+1024)
	if err := os.WriteFile(filepath.Join(env.WorkDir, "huge.txt"), []byte(hugeLine+"\nsecond\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Subdirectory.
	if err := os.Mkdir(filepath.Join(env.WorkDir, "sub"), 0755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	t.Run("full read with line numbers", func(t *testing.T) {
		out, err := ReadFileTool.Execute(ctx, env, json.RawMessage(`{"path":"sample.txt"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := "   1 | one\n   2 | two\n   3 | three\n   4 | four\n   5 | five\n"
		if out != want {
			t.Fatalf("got:\n%q\nwant:\n%q", out, want)
		}
	})

	t.Run("offset and limit with truncation footer", func(t *testing.T) {
		out, err := ReadFileTool.Execute(ctx, env, json.RawMessage(`{"path":"sample.txt","offset":2,"limit":2}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out, "   2 | two\n   3 | three\n") {
			t.Fatalf("missing expected lines in:\n%s", out)
		}
		if !strings.Contains(out, "[showing lines 2-3 of 5; pass offset=4 to read more]") {
			t.Fatalf("missing truncation footer in:\n%s", out)
		}
	})

	t.Run("empty file", func(t *testing.T) {
		out, err := ReadFileTool.Execute(ctx, env, json.RawMessage(`{"path":"empty.txt"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out != "(empty file)" {
			t.Fatalf("got %q, want (empty file)", out)
		}
	})

	t.Run("offset beyond EOF rejected", func(t *testing.T) {
		if _, err := ReadFileTool.Execute(ctx, env, json.RawMessage(`{"path":"sample.txt","offset":10}`)); err == nil {
			t.Fatal("expected error for out-of-bounds offset")
		}
	})

	t.Run("invalid offset or limit rejected", func(t *testing.T) {
		if _, err := ReadFileTool.Execute(ctx, env, json.RawMessage(`{"path":"sample.txt","offset":0}`)); err == nil {
			t.Fatal("expected error for offset=0")
		}
		if _, err := ReadFileTool.Execute(ctx, env, json.RawMessage(`{"path":"sample.txt","limit":0}`)); err == nil {
			t.Fatal("expected error for limit=0")
		}
	})

	t.Run("directory rejected", func(t *testing.T) {
		_, err := ReadFileTool.Execute(ctx, env, json.RawMessage(`{"path":"sub"}`))
		if err == nil || !strings.Contains(err.Error(), "list_dir") {
			t.Fatalf("expected directory error suggesting list_dir, got %v", err)
		}
	})

	t.Run("binary file rejected", func(t *testing.T) {
		_, err := ReadFileTool.Execute(ctx, env, json.RawMessage(`{"path":"bin.dat"}`))
		if err == nil || !strings.Contains(err.Error(), "binary") {
			t.Fatalf("expected binary file error, got %v", err)
		}
	})

	t.Run("huge line capped to maxReadBytes", func(t *testing.T) {
		out, err := ReadFileTool.Execute(ctx, env, json.RawMessage(`{"path":"huge.txt"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out, "[line truncated]") {
			t.Fatalf("expected line truncation marker, got len=%d", len(out))
		}
		if !strings.Contains(out, "[showing lines 1-1 of 2; pass offset=2 to read more]") {
			t.Fatalf("expected truncation footer in:\n%s", out[max(len(out)-120, 0):])
		}
	})
}

// TestWriteFileTool verifies creating files with parent directories, overwriting
// while preserving file permissions, directory rejection, and workspace containment.
func TestWriteFileTool(t *testing.T) {
	dir := t.TempDir()
	env, err := NewEnv(dir)
	if err != nil {
		t.Fatalf("NewEnv: %v", err)
	}
	ctx := context.Background()

	t.Run("create new file with parent dirs", func(t *testing.T) {
		out, err := WriteFileTool.Execute(ctx, env, json.RawMessage(`{"path":"nested/dir/hello.txt","content":"hello"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out, "created") || !strings.Contains(out, "5 bytes") {
			t.Fatalf("unexpected output: %q", out)
		}
		data, err := os.ReadFile(filepath.Join(env.WorkDir, "nested/dir/hello.txt"))
		if err != nil || string(data) != "hello" {
			t.Fatalf("file content = %q, err = %v", data, err)
		}
	})

	t.Run("overwrite preserves existing permissions", func(t *testing.T) {
		scriptPath := filepath.Join(env.WorkDir, "run.sh")
		if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\n"), 0755); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		out, err := WriteFileTool.Execute(ctx, env, json.RawMessage(`{"path":"run.sh","content":"#!/bin/sh\necho ok\n"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out, "overwrote") {
			t.Fatalf("expected overwrote in %q", out)
		}
		info, err := os.Stat(scriptPath)
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if info.Mode().Perm() != 0755 {
			t.Fatalf("perm = %v, want 0755", info.Mode().Perm())
		}
	})

	t.Run("directory target rejected", func(t *testing.T) {
		if err := os.Mkdir(filepath.Join(env.WorkDir, "adir"), 0755); err != nil {
			t.Fatalf("Mkdir: %v", err)
		}
		if _, err := WriteFileTool.Execute(ctx, env, json.RawMessage(`{"path":"adir","content":"x"}`)); err == nil {
			t.Fatal("expected error when writing to a directory")
		}
	})

	t.Run("workspace escape rejected", func(t *testing.T) {
		if _, err := WriteFileTool.Execute(ctx, env, json.RawMessage(`{"path":"../escape.txt","content":"x"}`)); err == nil {
			t.Fatal("expected error for workspace escape")
		}
	})
}

// TestEditFileTool verifies unique string replacement with permission preservation,
// match count errors, invalid arguments, binary file rejection, and directory rejection.
func TestEditFileTool(t *testing.T) {
	dir := t.TempDir()
	env, err := NewEnv(dir)
	if err != nil {
		t.Fatalf("NewEnv: %v", err)
	}
	ctx := context.Background()

	scriptPath := filepath.Join(env.WorkDir, "script.sh")
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\necho old\n"), 0755); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(env.WorkDir, "multi.txt"), []byte("dup\ndup\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(env.WorkDir, "bin.dat"), []byte("ELF\x00\x01"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.Mkdir(filepath.Join(env.WorkDir, "adir"), 0755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	t.Run("unique match replacement preserves permissions", func(t *testing.T) {
		out, err := EditFileTool.Execute(ctx, env, json.RawMessage(`{"path":"script.sh","old_string":"echo old","new_string":"echo new"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out, "Successfully edited script.sh") {
			t.Fatalf("unexpected output: %q", out)
		}
		data, err := os.ReadFile(scriptPath)
		if err != nil || string(data) != "#!/bin/sh\necho new\n" {
			t.Fatalf("content = %q, err = %v", data, err)
		}
		info, err := os.Stat(scriptPath)
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if info.Mode().Perm() != 0755 {
			t.Fatalf("perm = %v, want 0755", info.Mode().Perm())
		}
	})

	t.Run("zero matches rejected", func(t *testing.T) {
		_, err := EditFileTool.Execute(ctx, env, json.RawMessage(`{"path":"script.sh","old_string":"missing","new_string":"x"}`))
		if err == nil || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("expected not found error, got %v", err)
		}
	})

	t.Run("multiple matches rejected", func(t *testing.T) {
		_, err := EditFileTool.Execute(ctx, env, json.RawMessage(`{"path":"multi.txt","old_string":"dup","new_string":"one"}`))
		if err == nil || !strings.Contains(err.Error(), "matched 2 times") {
			t.Fatalf("expected multi-match error, got %v", err)
		}
	})

	t.Run("empty old_string rejected", func(t *testing.T) {
		_, err := EditFileTool.Execute(ctx, env, json.RawMessage(`{"path":"script.sh","old_string":"","new_string":"x"}`))
		if err == nil || !strings.Contains(err.Error(), "old_string must not be empty") {
			t.Fatalf("expected empty old_string error, got %v", err)
		}
	})

	t.Run("identical old_string and new_string rejected", func(t *testing.T) {
		_, err := EditFileTool.Execute(ctx, env, json.RawMessage(`{"path":"script.sh","old_string":"echo new","new_string":"echo new"}`))
		if err == nil || !strings.Contains(err.Error(), "must be different") {
			t.Fatalf("expected identical strings error, got %v", err)
		}
	})

	t.Run("binary file rejected", func(t *testing.T) {
		_, err := EditFileTool.Execute(ctx, env, json.RawMessage(`{"path":"bin.dat","old_string":"ELF","new_string":"BIN"}`))
		if err == nil || !strings.Contains(err.Error(), "binary") {
			t.Fatalf("expected binary file error, got %v", err)
		}
	})

	t.Run("directory rejected", func(t *testing.T) {
		_, err := EditFileTool.Execute(ctx, env, json.RawMessage(`{"path":"adir","old_string":"a","new_string":"b"}`))
		if err == nil || !strings.Contains(err.Error(), "directory") {
			t.Fatalf("expected directory error, got %v", err)
		}
	})
}

// TestListDirTool verifies default directory listing, empty directories,
// max_entries truncation, non-directory errors, and invalid max_entries validation.
func TestListDirTool(t *testing.T) {
	dir := t.TempDir()
	env, err := NewEnv(dir)
	if err != nil {
		t.Fatalf("NewEnv: %v", err)
	}
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(env.WorkDir, "a.txt"), []byte("hello"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(env.WorkDir, "b.txt"), []byte("world!"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.Mkdir(filepath.Join(env.WorkDir, "empty"), 0755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.Mkdir(filepath.Join(env.WorkDir, "sub"), 0755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	t.Run("default dot listing", func(t *testing.T) {
		out, err := ListDirTool.Execute(ctx, env, json.RawMessage(`{}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := "a.txt (5 B)\nb.txt (6 B)\nempty/\nsub/"
		if out != want {
			t.Fatalf("got:\n%q\nwant:\n%q", out, want)
		}
	})

	t.Run("empty directory", func(t *testing.T) {
		out, err := ListDirTool.Execute(ctx, env, json.RawMessage(`{"path":"empty"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out != "(empty directory)" {
			t.Fatalf("got %q, want (empty directory)", out)
		}
	})

	t.Run("max_entries truncation", func(t *testing.T) {
		out, err := ListDirTool.Execute(ctx, env, json.RawMessage(`{"max_entries":2}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := "a.txt (5 B)\nb.txt (6 B)\n[showing 2 of 4 entries]"
		if out != want {
			t.Fatalf("got:\n%q\nwant:\n%q", out, want)
		}
	})

	t.Run("non-directory rejected", func(t *testing.T) {
		_, err := ListDirTool.Execute(ctx, env, json.RawMessage(`{"path":"a.txt"}`))
		if err == nil || !strings.Contains(err.Error(), "not a directory") {
			t.Fatalf("expected non-directory error, got %v", err)
		}
	})

	t.Run("invalid max_entries rejected", func(t *testing.T) {
		_, err := ListDirTool.Execute(ctx, env, json.RawMessage(`{"max_entries":0}`))
		if err == nil || !strings.Contains(err.Error(), "max_entries must be >= 1") {
			t.Fatalf("expected invalid max_entries error, got %v", err)
		}
	})
}

// TestGlobTool verifies single-level and recursive glob matching, .git skipping,
// max_results truncation, empty match output, and empty pattern rejection.
func TestGlobTool(t *testing.T) {
	dir := t.TempDir()
	env, err := NewEnv(dir)
	if err != nil {
		t.Fatalf("NewEnv: %v", err)
	}
	ctx := context.Background()

	files := []string{
		"a.go",
		"sub/b.go",
		"sub/deep/c.go",
		"sub/note.txt",
		".git/config",
		".git/ignored.go",
	}
	for _, rel := range files {
		full := filepath.Join(env.WorkDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(full, []byte("x"), 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}

	t.Run("star matches top-level only", func(t *testing.T) {
		out, err := GlobTool.Execute(ctx, env, json.RawMessage(`{"pattern":"*.go"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out != "a.go" {
			t.Fatalf("got %q, want %q", out, "a.go")
		}
	})

	t.Run("double-star matches recursively and skips .git", func(t *testing.T) {
		out, err := GlobTool.Execute(ctx, env, json.RawMessage(`{"pattern":"**/*.go"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := "a.go\nsub/b.go\nsub/deep/c.go"
		if out != want {
			t.Fatalf("got:\n%q\nwant:\n%q", out, want)
		}
		if strings.Contains(out, ".git") {
			t.Fatalf("expected .git to be skipped, got %q", out)
		}
	})

	t.Run("max_results truncation", func(t *testing.T) {
		out, err := GlobTool.Execute(ctx, env, json.RawMessage(`{"pattern":"**/*.go","max_results":2}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := "a.go\nsub/b.go\n\n[truncated: showing 2 of 3 matches]"
		if out != want {
			t.Fatalf("got:\n%q\nwant:\n%q", out, want)
		}
	})

	t.Run("no matches", func(t *testing.T) {
		out, err := GlobTool.Execute(ctx, env, json.RawMessage(`{"pattern":"*.rs"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out != "(no matches)" {
			t.Fatalf("got %q, want (no matches)", out)
		}
	})

	t.Run("empty pattern rejected", func(t *testing.T) {
		_, err := GlobTool.Execute(ctx, env, json.RawMessage(`{"pattern":"   "}`))
		if err == nil || !strings.Contains(err.Error(), "pattern must not be empty") {
			t.Fatalf("expected empty pattern error, got %v", err)
		}
	})
}

// TestGrepTool verifies regex and fixed-string search, include glob filtering,
// single-file search, binary file skipping, max_results truncation, and invalid regex errors.
func TestGrepTool(t *testing.T) {
	dir := t.TempDir()
	env, err := NewEnv(dir)
	if err != nil {
		t.Fatalf("NewEnv: %v", err)
	}
	ctx := context.Background()

	testFiles := map[string][]byte{
		"main.go":          []byte("package main\nfunc hello() {}\nfunc world() {}\n"),
		"sub/helper.go":    []byte("package sub\nfunc helper123() {}\n"),
		"readme.md":        []byte("hello world\n"),
		"literal.txt":      []byte("a+b(c)\naXbXc\n"),
		"bin.dat":          []byte("hello\x00world\n"),
		".git/ignored.txt": []byte("hello\n"),
	}
	for rel, content := range testFiles {
		full := filepath.Join(env.WorkDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(full, content, 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}

	t.Run("regex match across workspace", func(t *testing.T) {
		out, err := GrepTool.Execute(ctx, env, json.RawMessage(`{"pattern":"func [a-z]+[0-9]*"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for _, want := range []string{
			"main.go:2: func hello() {}",
			"main.go:3: func world() {}",
			"sub/helper.go:2: func helper123() {}",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in:\n%s", want, out)
			}
		}
	})

	t.Run("fixed_strings literal match", func(t *testing.T) {
		out, err := GrepTool.Execute(ctx, env, json.RawMessage(`{"pattern":"a+b(c)","fixed_strings":true}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out != "literal.txt:1: a+b(c)" {
			t.Fatalf("got %q, want %q", out, "literal.txt:1: a+b(c)")
		}
	})

	t.Run("include glob filter", func(t *testing.T) {
		out, err := GrepTool.Execute(ctx, env, json.RawMessage(`{"pattern":"hello","include":"*.md"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out != "readme.md:1: hello world" {
			t.Fatalf("got %q, want %q", out, "readme.md:1: hello world")
		}
	})

	t.Run("single file path", func(t *testing.T) {
		out, err := GrepTool.Execute(ctx, env, json.RawMessage(`{"pattern":"hello","path":"main.go"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out != "main.go:2: func hello() {}" {
			t.Fatalf("got %q, want %q", out, "main.go:2: func hello() {}")
		}
	})

	t.Run("binary file skipped", func(t *testing.T) {
		out, err := GrepTool.Execute(ctx, env, json.RawMessage(`{"pattern":"hello"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if strings.Contains(out, "bin.dat") || strings.Contains(out, ".git") {
			t.Fatalf("expected binary and .git files to be skipped, got:\n%s", out)
		}
	})

	t.Run("max_results truncation", func(t *testing.T) {
		out, err := GrepTool.Execute(ctx, env, json.RawMessage(`{"pattern":"func","max_results":2}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out, "... (truncated at 2 matches)") {
			t.Fatalf("expected truncation footer in:\n%s", out)
		}
	})

	t.Run("invalid regex error", func(t *testing.T) {
		_, err := GrepTool.Execute(ctx, env, json.RawMessage(`{"pattern":"[unclosed"}`))
		if err == nil || !strings.Contains(err.Error(), "invalid pattern") {
			t.Fatalf("expected invalid pattern error, got %v", err)
		}
	})
}

// TestRunShellTool verifies destructive command blocking, approval enforcement,
// execution inside env.WorkDir, and timeout termination.
func TestRunShellTool(t *testing.T) {
	dir := t.TempDir()
	env, err := NewEnv(dir)
	if err != nil {
		t.Fatalf("NewEnv: %v", err)
	}
	ctx := context.Background()

	t.Run("destructive commands rejected", func(t *testing.T) {
		envWithApprove := env
		envWithApprove.Approve = func(context.Context, string, string) (bool, error) {
			return true, nil
		}
		for _, cmd := range []string{"rm -rf /tmp/x", "mkfs.ext4 /dev/sda"} {
			_, err := RunShellTool.Execute(ctx, envWithApprove, json.RawMessage(`{"command":"`+cmd+`"}`))
			if err == nil || !strings.Contains(err.Error(), "destructive pattern") {
				t.Fatalf("command %q: expected destructive pattern error, got %v", cmd, err)
			}
		}
	})

	t.Run("nil Approve denied", func(t *testing.T) {
		envNoApprove := env
		envNoApprove.Approve = nil
		_, err := RunShellTool.Execute(ctx, envNoApprove, json.RawMessage(`{"command":"echo hi"}`))
		if err == nil || !strings.Contains(err.Error(), "no approval handler configured") {
			t.Fatalf("expected nil Approve error, got %v", err)
		}
	})

	t.Run("user rejection denied", func(t *testing.T) {
		envReject := env
		envReject.Approve = func(context.Context, string, string) (bool, error) {
			return false, nil
		}
		_, err := RunShellTool.Execute(ctx, envReject, json.RawMessage(`{"command":"echo hi"}`))
		if err == nil || !strings.Contains(err.Error(), "rejected by user") {
			t.Fatalf("expected user rejection error, got %v", err)
		}
	})

	t.Run("approved execution in WorkDir", func(t *testing.T) {
		envApprove := env
		envApprove.Approve = func(context.Context, string, string) (bool, error) {
			return true, nil
		}

		out, err := RunShellTool.Execute(ctx, envApprove, json.RawMessage(`{"command":"pwd"}`))
		if err != nil {
			t.Fatalf("pwd unexpected error: %v", err)
		}
		if !strings.Contains(out, "exit code: 0") || !strings.Contains(out, env.WorkDir) {
			t.Fatalf("pwd output = %q, want exit code 0 and %q", out, env.WorkDir)
		}

		out, err = RunShellTool.Execute(ctx, envApprove, json.RawMessage(`{"command":"echo hi"}`))
		if err != nil {
			t.Fatalf("echo unexpected error: %v", err)
		}
		if strings.TrimSpace(out) != "exit code: 0\nhi" {
			t.Fatalf("echo output = %q, want %q", out, "exit code: 0\nhi")
		}
	})

	t.Run("timeout kills process", func(t *testing.T) {
		envApprove := env
		envApprove.Approve = func(context.Context, string, string) (bool, error) {
			return true, nil
		}
		_, err := RunShellTool.Execute(ctx, envApprove, json.RawMessage(`{"command":"sleep 5","timeout_seconds":1}`))
		if err == nil || !strings.Contains(err.Error(), "timed out after 1 seconds") {
			t.Fatalf("expected timeout error, got %v", err)
		}
	})
}
