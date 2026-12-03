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
