package s3svc_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/brein/awstool/internal/s3svc"
)

func TestCreateFolder(t *testing.T) {
	var mu sync.Mutex
	puts := make(map[string]string)
	svc := listObjectsTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("unexpected method %s for %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		puts[r.URL.Path] = string(body)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})

	key, err := svc.CreateFolder("test", "bucket", "", "logs")
	if err != nil || key != "logs/" {
		t.Fatalf("CreateFolder single = (%q, %v), want (%q, nil)", key, err, "logs/")
	}

	key, err = svc.CreateFolder("test", "bucket", "env/prod", "/2026/12/")
	if err != nil || key != "env/prod/2026/12/" {
		t.Fatalf("CreateFolder nested = (%q, %v), want (%q, nil)", key, err, "env/prod/2026/12/")
	}

	key, err = svc.CreateFolder("test", "bucket", "a/", `\win\sub\`)
	if err != nil || key != "a/win/sub/" {
		t.Fatalf("CreateFolder backslash = (%q, %v), want (%q, nil)", key, err, "a/win/sub/")
	}

	mu.Lock()
	if got, ok := puts["/bucket/logs/"]; !ok || got != "" {
		t.Fatalf("expected empty PUT for /bucket/logs/, got ok=%v body=%q", ok, got)
	}
	if got, ok := puts["/bucket/env/prod/2026/12/"]; !ok || got != "" {
		t.Fatalf("expected empty PUT for /bucket/env/prod/2026/12/, got ok=%v body=%q", ok, got)
	}
	mu.Unlock()

	for _, bad := range []string{"", "   ", "///", "a//b", ".", "..", "a/../b", "a/./b"} {
		if k, err := svc.CreateFolder("test", "bucket", "", bad); err == nil {
			t.Fatalf("CreateFolder(%q) succeeded with %q, want error", bad, k)
		}
	}
}

func TestUploadDirectory(t *testing.T) {
	var mu sync.Mutex
	puts := make(map[string]string)
	svc := listObjectsTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("unexpected method %s for %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		puts[r.URL.Path] = string(body)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})

	// Nested directory with files and an empty leaf folder.
	rootDir := filepath.Join(t.TempDir(), "assets")
	if err := os.MkdirAll(filepath.Join(rootDir, "nested", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(rootDir, "empty-leaf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "root.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "nested", "deep", "app.json"), []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var events []s3svc.ProgressEvent
	s3svc.EmitHook = func(ev s3svc.ProgressEvent) {
		events = append(events, ev)
	}
	t.Cleanup(func() { s3svc.EmitHook = nil })

	res, err := svc.UploadDirectory("test", "bucket", "backup", rootDir)
	if err != nil {
		t.Fatalf("UploadDirectory: %v", err)
	}
	if res.RootPrefix != "backup/assets/" || res.TotalFiles != 2 || res.Uploaded != 2 || res.Folders != 1 || len(res.Errors) != 0 {
		t.Fatalf("unexpected UploadDirResult: %+v", res)
	}
	if res.TotalBytes != int64(len("hello")+len(`{"ok":true}`)) {
		t.Fatalf("TotalBytes = %d", res.TotalBytes)
	}

	mu.Lock()
	if puts["/bucket/backup/assets/root.txt"] != "hello" {
		t.Fatalf("root.txt content = %q", puts["/bucket/backup/assets/root.txt"])
	}
	if puts["/bucket/backup/assets/nested/deep/app.json"] != `{"ok":true}` {
		t.Fatalf("app.json content = %q", puts["/bucket/backup/assets/nested/deep/app.json"])
	}
	if body, ok := puts["/bucket/backup/assets/empty-leaf/"]; !ok || body != "" {
		t.Fatalf("empty-leaf placeholder missing or non-empty: ok=%v body=%q", ok, body)
	}
	if _, ok := puts["/bucket/backup/assets/nested/"]; ok {
		t.Fatalf("non-empty parent dir should not create placeholder")
	}
	mu.Unlock()

	if len(events) == 0 {
		t.Fatalf("expected progress events")
	}
	for i, ev := range events {
		isLast := i == len(events)-1
		if ev.Done != isLast {
			t.Fatalf("event[%d].Done = %v, want %v (%+v)", i, ev.Done, isLast, ev)
		}
		if ev.TotalFiles != 2 {
			t.Fatalf("event[%d].TotalFiles = %d, want 2", i, ev.TotalFiles)
		}
	}
	last := events[len(events)-1]
	if last.CompletedFiles != 2 || last.Loaded != last.Total || last.Percent != 100 {
		t.Fatalf("last event = %+v", last)
	}

	// Completely empty directory creates a single root placeholder.
	emptyRoot := filepath.Join(t.TempDir(), "empty-root")
	if err := os.MkdirAll(emptyRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	events = nil
	res2, err := svc.UploadDirectory("test", "bucket", "", emptyRoot)
	if err != nil {
		t.Fatalf("UploadDirectory empty root: %v", err)
	}
	if res2.TotalFiles != 0 || res2.Uploaded != 0 || res2.Folders != 1 || res2.RootPrefix != "empty-root/" {
		t.Fatalf("empty root result = %+v", res2)
	}
	mu.Lock()
	if body, ok := puts["/bucket/empty-root/"]; !ok || body != "" {
		t.Fatalf("empty-root placeholder missing: ok=%v body=%q", ok, body)
	}
	mu.Unlock()
	if len(events) != 1 || !events[0].Done || events[0].Percent != 100 {
		t.Fatalf("empty root events = %+v", events)
	}

	// Passing a file path returns an error.
	filePath := filepath.Join(rootDir, "root.txt")
	if _, err := svc.UploadDirectory("test", "bucket", "", filePath); err == nil || !strings.Contains(err.Error(), "不是文件夹") {
		t.Fatalf("expected non-dir error, got %v", err)
	}
}
