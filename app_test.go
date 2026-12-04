package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExplorerArgs(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "中文 note.md")
	if err := os.WriteFile(file, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("directory opens itself", func(t *testing.T) {
		args, err := explorerArgs(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(args) != 1 || args[0] != root {
			t.Fatalf("args = %q, want [%q]", args, root)
		}
	})

	t.Run("file is selected", func(t *testing.T) {
		args, err := explorerArgs(file)
		if err != nil {
			t.Fatal(err)
		}
		want := "/select," + file
		if len(args) != 1 || args[0] != want {
			t.Fatalf("args = %q, want [%q]", args, want)
		}
	})

	t.Run("missing path returns an error", func(t *testing.T) {
		if _, err := explorerArgs(filepath.Join(root, "missing")); err == nil {
			t.Fatal("expected an error for a missing path")
		}
	})
}

func TestAbsolutePathRejectsEmptyValue(t *testing.T) {
	if _, err := absolutePath("   "); err == nil {
		t.Fatal("expected an error for an empty path")
	}
}

func TestParseWailsVersion(t *testing.T) {
	if got := NewApp().AppVersion(); got != "0.1.2" {
		t.Fatalf("AppVersion() = %q, want %q", got, "0.1.2")
	}
	if got := parseWailsVersion([]byte(`{"info":{"productVersion":"v1.2.3"}}`)); got != "1.2.3" {
		t.Fatalf("parseWailsVersion = %q, want %q", got, "1.2.3")
	}
	if got := parseWailsVersion([]byte(`not json`)); got != "" {
		t.Fatalf("invalid json version = %q, want empty", got)
	}
}

func TestDecodePNGDataURL(t *testing.T) {
	valid := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	got, err := decodePNGDataURL(valid)
	if err != nil {
		t.Fatalf("valid PNG failed: %v", err)
	}
	if len(got) < len(pngMagicHeader) {
		t.Fatalf("decoded png too short: %d", len(got))
	}
	for _, bad := range []string{"", "data:image/jpeg;base64,/9j/", "data:image/png;base64,not-valid-base64!", "data:image/png;base64,aGVsbG8="} {
		if _, err := decodePNGDataURL(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func TestSanitizeExportFilename(t *testing.T) {
	cases := map[string]string{
		"知识库":          "知识库.png",
		`a/b:c*d?"<>|`: "a-b-c-d.png",
		`  \  `:        "branchopus-tree.png",
		"report.png":   "report.png",
	}
	for in, want := range cases {
		if got := sanitizeExportFilename(in); got != want {
			t.Fatalf("sanitizeExportFilename(%q) = %q, want %q", in, got, want)
		}
	}
}
