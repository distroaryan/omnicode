package tool

import (
	"os"
	"path/filepath"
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
