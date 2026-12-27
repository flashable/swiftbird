package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestPrepareRuntimeConfigRewritesRelativeCachePathAndClashAPI(t *testing.T) {
	in := []byte(`{"experimental":{"cache_file":{"enabled":true}}}`)
	dataDir := t.TempDir()
	out := prepareRuntimeConfig(in, "127.0.0.1:19090", dataDir)

	var parsed struct {
		Experimental struct {
			CacheFile struct {
				Enabled bool   `json:"enabled"`
				Path    string `json:"path"`
			} `json:"cache_file"`
			ClashAPI struct {
				ExternalController string `json:"external_controller"`
			} `json:"clash_api"`
		} `json:"experimental"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	wantPath := filepath.Join(dataDir, "cache.db")
	if !parsed.Experimental.CacheFile.Enabled || parsed.Experimental.CacheFile.Path != wantPath {
		t.Fatalf("unexpected cache_file: %+v (want path=%s)", parsed.Experimental.CacheFile, wantPath)
	}
	if parsed.Experimental.ClashAPI.ExternalController != "127.0.0.1:19090" {
		t.Fatalf("unexpected clash_api: %+v", parsed.Experimental.ClashAPI)
	}
}

func TestCleanSingBoxErrorStripsANSI(t *testing.T) {
	got := cleanSingBoxError("\x1b[31mFATAL\x1b[0m[0000] open cache.db: no such file or directory\n")
	want := "FATAL[0000] open cache.db: no such file or directory"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
