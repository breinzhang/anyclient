package s3svc_test

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/brein/awstool/internal/awscfg"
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

func TestLocalStackLargeMixedDirectoryPaginationAndSearch(t *testing.T) {
	store := localStackUp(t)
	svc := s3svc.NewService(store)
	conn, err := store.GetS3(lsProfile)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	client, err := awscfg.S3Client(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}

	bucket := "awstool-large-mixed-bucket"
	drain := func() {
		var token *string
		for {
			out, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
				Bucket:            &bucket,
				ContinuationToken: token,
			})
			if err != nil {
				break
			}
			if len(out.Contents) > 0 {
				ids := make([]s3types.ObjectIdentifier, 0, len(out.Contents))
				for _, o := range out.Contents {
					ids = append(ids, s3types.ObjectIdentifier{Key: o.Key})
				}
				_, _ = client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
					Bucket: &bucket,
					Delete: &s3types.Delete{Objects: ids},
				})
			}
			if out.IsTruncated == nil || !*out.IsTruncated || out.NextContinuationToken == nil {
				break
			}
			token = out.NextContinuationToken
		}
		_ = svc.DeleteBucket(lsProfile, bucket)
	}
	drain()
	defer drain()

	if err := svc.CreateBucket(lsProfile, bucket, false); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}

	keys := make([]string, 0, 1106)
	keys = append(keys, "data/")
	for i := 1; i <= 600; i++ {
		keys = append(keys, fmt.Sprintf("data/file-%04d.txt", i))
	}
	for i := 1; i <= 500; i++ {
		keys = append(keys, fmt.Sprintf("data/dir-%04d/nested.txt", i))
	}
	keys = append(keys,
		"data/hyrontest/inside.txt",
		"data/hyrontest-file.txt",
		"data/my folder/a+b.txt",
		"data/中文目录/文件.txt",
	)

	var idx atomic.Int64
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(idx.Add(1)) - 1
				if i >= len(keys) {
					return
				}
				if _, err := client.PutObject(ctx, &s3.PutObjectInput{
					Bucket: &bucket,
					Key:    aws.String(keys[i]),
				}); err != nil {
					t.Errorf("PutObject %s: %v", keys[i], err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if t.Failed() {
		t.FailNow()
	}

	root, err := svc.ListObjects(lsProfile, bucket, "", "", 100)
	if err != nil {
		t.Fatalf("root list: %v", err)
	}
	if len(root.Prefixes) != 1 || root.Prefixes[0] != "data/" || len(root.Objects) != 0 {
		t.Fatalf("root list = %+v", root)
	}

	seen := make(map[string]struct{})
	var firstNext string
	var secondObjects, secondPrefixes []string
	token := ""
	pages := 0
	for {
		res, err := svc.ListObjects(lsProfile, bucket, "data/", token, 100)
		if err != nil {
			t.Fatalf("page %d: %v", pages+1, err)
		}
		pages++
		t.Logf("page %d: objects=%d prefixes=%d nextToken=%q", pages, len(res.Objects), len(res.Prefixes), res.NextToken)
		if pages == 1 {
			if len(res.Objects)+len(res.Prefixes) != 100 || res.NextToken == "" {
				t.Fatalf("page 1 expected 100 entries with NextToken, got objects=%d prefixes=%d next=%q", len(res.Objects), len(res.Prefixes), res.NextToken)
			}
			firstNext = res.NextToken
		}
		if pages == 2 {
			for _, o := range res.Objects {
				secondObjects = append(secondObjects, o.Key)
			}
			secondPrefixes = append(secondPrefixes, res.Prefixes...)
		}
		for _, o := range res.Objects {
			if o.Key == "data/" {
				t.Fatalf("directory placeholder data/ should not be listed")
			}
			if _, dup := seen[o.Key]; dup {
				t.Fatalf("duplicate object %q", o.Key)
			}
			seen[o.Key] = struct{}{}
		}
		for _, p := range res.Prefixes {
			if _, dup := seen[p]; dup {
				t.Fatalf("duplicate prefix %q", p)
			}
			seen[p] = struct{}{}
		}
		if res.NextToken == "" {
			break
		}
		token = res.NextToken
	}

	// 600 files + 500 dirs + hyrontest/ + hyrontest-file.txt + my folder/ + 中文目录/ = 1104 entries
	if len(seen) != 1104 {
		t.Fatalf("total listed entries = %d, want 1104", len(seen))
	}

	// Verify revisiting page 2 with the page 1 NextToken produces the exact same page.
	back2, err := svc.ListObjects(lsProfile, bucket, "data/", firstNext, 100)
	if err != nil {
		t.Fatalf("back to page 2: %v", err)
	}
	if len(back2.Objects) != len(secondObjects) || len(back2.Prefixes) != len(secondPrefixes) {
		t.Fatalf("page 2 mismatch: got (%d, %d), want (%d, %d)", len(back2.Objects), len(back2.Prefixes), len(secondObjects), len(secondPrefixes))
	}

	// Search data/hyrontest
	srch, err := svc.ListObjects(lsProfile, bucket, "data/hyrontest", "", 100)
	if err != nil {
		t.Fatalf("search hyrontest: %v", err)
	}
	if len(srch.Prefixes) != 1 || srch.Prefixes[0] != "data/hyrontest/" ||
		len(srch.Objects) != 1 || srch.Objects[0].Key != "data/hyrontest-file.txt" || srch.NextToken != "" {
		t.Fatalf("search hyrontest = %+v", srch)
	}

	// Verify URL-encoded keys with spaces and literal '+' and Chinese characters
	special, err := svc.ListObjects(lsProfile, bucket, "data/my folder/", "", 100)
	if err != nil {
		t.Fatalf("list my folder: %v", err)
	}
	if len(special.Objects) != 1 || special.Objects[0].Key != "data/my folder/a+b.txt" {
		t.Fatalf("special key decoding = %+v", special)
	}
}
