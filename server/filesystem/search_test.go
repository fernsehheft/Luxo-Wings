package filesystem

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFilesystem_Search(t *testing.T) {
	fs, rfs := NewFs()
	for _, d := range []string{"plugins/Essentials", "plugins/LuckPerms", "logs"} {
		if err := os.MkdirAll(filepath.Join(rfs.root, "server", d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"server.properties", "plugins/Essentials/config.yml", "plugins/LuckPerms/CONFIG.yml", "logs/latest.log"} {
		if err := rfs.CreateServerFileFromString(f, "x"); err != nil {
			t.Fatal(err)
		}
	}

	res, truncated, err := fs.Search(context.Background(), "/", "config", 50)
	if err != nil {
		t.Fatal(err)
	}
	if truncated || len(res) != 2 {
		t.Fatalf("expected 2 results, got %d (truncated=%v): %+v", len(res), truncated, res)
	}
	if res[0].Size != 1 || res[0].Modified == "" {
		t.Fatalf("expected size 1 and a modified time: %+v", res[0])
	}
	if res[0].Path != "/plugins/Essentials/config.yml" || res[1].Path != "/plugins/LuckPerms/CONFIG.yml" {
		t.Fatalf("unexpected paths: %+v", res)
	}

	// Search only below a sub directory, folders match too.
	res, _, err = fs.Search(context.Background(), "/plugins", "luck", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || !res[0].Directory || res[0].Path != "/plugins/LuckPerms" {
		t.Fatalf("unexpected result: %+v", res)
	}

	// Limit reached → truncated.
	res, truncated, _ = fs.Search(context.Background(), "/", "o", 1)
	if len(res) != 1 || !truncated {
		t.Fatalf("expected 1 truncated result, got %d (truncated=%v)", len(res), truncated)
	}

	// Empty pattern → nothing, missing directory → error.
	if res, _, _ := fs.Search(context.Background(), "/", "  ", 50); len(res) != 0 {
		t.Fatalf("expected no results for empty pattern")
	}
	if _, _, err := fs.Search(context.Background(), "/missing", "x", 50); err == nil {
		t.Fatalf("expected an error for a missing directory")
	}
}
