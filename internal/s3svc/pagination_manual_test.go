package s3svc_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/brein/awstool/internal/s3svc"
)

// Manual check: S3 pagination forward + "back to page N" semantics used by the UI.
func TestPaginationRoundTripManual(t *testing.T) {
	store := localStackUp(t)
	svc := s3svc.NewService(store)

	bucket := "awstool-page-bucket"
	drain := func() {
		if list, err := svc.ListObjects(lsProfile, bucket, "page/", "", 1000); err == nil {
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
		t.Fatal(err)
	}
	for i := 1; i <= 120; i++ {
		p := fmt.Sprintf("/tmp/pg-%d.txt", i)
		if err := os.WriteFile(p, []byte(fmt.Sprintf("obj %d", i)), 0o644); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Remove(p) }()
		if err := svc.PutObject(lsProfile, bucket, fmt.Sprintf("page/obj-%04d.txt", i), p); err != nil {
			t.Fatal(err)
		}
	}

	p1, err := svc.ListObjects(lsProfile, bucket, "page/", "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(p1.Objects) != 50 || p1.NextToken == "" {
		t.Fatalf("page1: %d objects, token empty=%v", len(p1.Objects), p1.NextToken == "")
	}
	p2, err := svc.ListObjects(lsProfile, bucket, "page/", p1.NextToken, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(p2.Objects) != 50 || p2.NextToken == "" {
		t.Fatalf("page2: %d objects, token empty=%v", len(p2.Objects), p2.NextToken == "")
	}
	if p1.Objects[0].Key == p2.Objects[0].Key {
		t.Fatal("page2 shows same objects as page1")
	}
	p3, err := svc.ListObjects(lsProfile, bucket, "page/", p2.NextToken, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(p3.Objects) != 20 || p3.NextToken != "" {
		t.Fatalf("page3: %d objects, hasNext=%v", len(p3.Objects), p3.NextToken != "")
	}
	// UI "上一页" refetches an earlier page with its stacked token
	back, err := svc.ListObjects(lsProfile, bucket, "page/", p1.NextToken, 50)
	if err != nil {
		t.Fatal(err)
	}
	if back.Objects[0].Key != p2.Objects[0].Key || len(back.Objects) != 50 {
		t.Fatalf("back-to-page2 mismatch: %d first=%s", len(back.Objects), back.Objects[0].Key)
	}
	fmt.Println("pagination roundtrip OK")
}
