package s3svc_test

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/brein/awstool/internal/s3svc"
)

// TestLocalStackS3Scale covers the M5 acceptance at scale: a real 100MB
// multipart upload (manager.Uploader default part size 5MB => 20 parts) with
// smooth monotonic progress events, byte-identical download with progress,
// 100-object batch upload/delete round trip.
func TestLocalStackS3Scale(t *testing.T) {
	store := localStackUp(t)
	svc := s3svc.NewService(store)

	bucket := "awstool-scale-bucket"
	drain := func() {
		if list, err := svc.ListObjects(lsProfile, bucket, "", "", 1000); err == nil {
			var keys []string
			for _, o := range list.Objects {
				keys = append(keys, o.Key)
			}
			if len(keys) > 0 {
				_, _ = svc.DeleteObjects(lsProfile, bucket, keys)
			}
		}
		_ = svc.DeleteBucket(lsProfile, bucket)
	}
	drain()
	defer drain()
	if err := svc.CreateBucket(lsProfile, bucket, false); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}

	// ---- 100MB upload with progress assertions ----
	const size = 100 << 20
	body := make([]byte, size)
	if _, err := rand.Read(body); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "huge.bin")
	if err := os.WriteFile(src, body, 0o644); err != nil {
		t.Fatal(err)
	}

	var (
		mu       sync.Mutex
		upEvents []s3svc.ProgressEvent
	)
	s3svc.EmitHook = func(p s3svc.ProgressEvent) {
		mu.Lock()
		upEvents = append(upEvents, p)
		mu.Unlock()
	}
	defer func() { s3svc.EmitHook = nil }()

	upStart := time.Now()
	if err := svc.PutObject(lsProfile, bucket, "scale/huge.bin", src); err != nil {
		t.Fatalf("PutObject 100MB: %v", err)
	}
	upElapsed := time.Since(upStart)
	t.Logf("100MB upload took %s", upElapsed)

	mu.Lock()
	events := append([]s3svc.ProgressEvent(nil), upEvents...)
	mu.Unlock()
	if len(events) < 10 {
		t.Fatalf("progress too coarse: only %d events for a 20-part upload", len(events))
	}
	var last float64
	nonMonotonic := 0
	doneSeen := false
	for _, e := range events {
		if e.Percent < last-0.001 {
			nonMonotonic++
		}
		last = e.Percent
		if e.Done {
			doneSeen = true
		}
	}
	if nonMonotonic > 0 {
		t.Fatalf("progress not monotonic: %d regressions", nonMonotonic)
	}
	if last < 99 || !doneSeen {
		t.Fatalf("progress never reached ~100%%/done: last=%.1f done=%v", last, doneSeen)
	}

	// ---- download with progress, byte-identical ----
	dst := filepath.Join(t.TempDir(), "huge-out.bin")
	if err := svc.DownloadObject(lsProfile, bucket, "scale/huge.bin", dst); err != nil {
		t.Fatalf("DownloadObject 100MB: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("100MB download content mismatch")
	}

	// ---- 100 small objects: batch upload then batch delete ----
	for i := 0; i < 100; i++ {
		p := filepath.Join(t.TempDir(), fmt.Sprintf("s%d.txt", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("object %d", i)), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := svc.PutObject(lsProfile, bucket, fmt.Sprintf("scale/obj-%03d.txt", i), p); err != nil {
			t.Fatalf("PutObject small %d: %v", i, err)
		}
	}
	list, err := svc.ListObjects(lsProfile, bucket, "scale/", "", 1000)
	if err != nil {
		t.Fatalf("ListObjects: %v", err)
	}
	if got100 := len(list.Objects); got100 != 101 { // 100 small + huge.bin
		t.Fatalf("listed %d objects under scale/, want 101", got100)
	}
	var keys []string
	for _, o := range list.Objects {
		keys = append(keys, o.Key)
	}
	res, err := svc.DeleteObjects(lsProfile, bucket, keys)
	if err != nil {
		t.Fatalf("DeleteObjects 100+: %v", err)
	}
	if res.Deleted != 101 || len(res.Errors) > 0 {
		t.Fatalf("batch delete = %+v", res)
	}
	fmt.Println("100MB multipart upload/download + 101-object batch delete OK")
}
