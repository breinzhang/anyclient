package s3svc_test

import (
	"bytes"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/brein/awstool/internal/profile"
	"github.com/brein/awstool/internal/s3svc"
)

const (
	lsProfile = "ls-test"
	lsURL     = "http://localhost:4566"
	bucket    = "anyclient-itest-bucket"
)

func localStackUp(t *testing.T) *profile.Store {
	t.Helper()
	conn, err := net.DialTimeout("tcp", "localhost:4566", time.Second)
	if err != nil {
		t.Skip("LocalStack not running on :4566")
	}
	_ = conn.Close()

	store := profile.NewStoreAt(t.TempDir() + "/config.json")
	if err := store.SaveS3(profile.AWSConn{
		Name:         lsProfile,
		EndpointURL:  lsURL,
		Region:       "us-east-1",
		IsLocalStack: true,
		PathStyle:    true,
	}); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestLocalStackS3(t *testing.T) {
	store := localStackUp(t)
	svc := s3svc.NewService(store)

	// drain-then-delete: the bucket may hold leftovers from an interrupted run.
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

	// Upload a 10MB random file (multipart threshold is 5MB in manager default
	// config? Default part size is 5MB -> exercises the multipart path).
	body := make([]byte, 10<<20)
	if _, err := rand.Read(body); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(src, body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := svc.PutObject(lsProfile, bucket, "files/big.bin", src); err != nil {
		t.Fatalf("PutObject 10MB: %v", err)
	}

	// Download and compare bytes.
	dst := filepath.Join(t.TempDir(), "out.bin")
	if err := svc.DownloadObject(lsProfile, bucket, "files/big.bin", dst); err != nil {
		t.Fatalf("DownloadObject: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("downloaded content mismatch")
	}

	// Batch upload 50 small objects then list.
	for i := 0; i < 50; i++ {
		p := filepath.Join(t.TempDir(), "small")
		if err := os.WriteFile(p, []byte("hello "+time.Now().String()), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := svc.PutObject(lsProfile, bucket, "batch/small-"+string(rune('a'+i%26))+"-"+fmtInt(i)+".txt", p); err != nil {
			t.Fatalf("PutObject small %d: %v", i, err)
		}
	}
	list, err := svc.ListObjects(lsProfile, bucket, "batch/", "", 1000)
	if err != nil {
		t.Fatalf("ListObjects: %v", err)
	}
	if len(list.Objects) != 50 {
		t.Fatalf("batch list = %d objects", len(list.Objects))
	}

	// Copy across prefixes within the bucket (cross-bucket copy uses the same API).
	if err := svc.CopyObject(lsProfile, bucket, "files/big.bin", bucket, "copied/big.bin"); err != nil {
		t.Fatalf("CopyObject: %v", err)
	}

	// Prefix listing shows files/ prefix.
	list, err = svc.ListObjects(lsProfile, bucket, "", "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Prefixes) == 0 {
		t.Fatalf("no common prefixes: %+v", list)
	}

	// Batch delete the 50 small objects.
	var keys []string
	for _, o := range list.Objects {
		keys = append(keys, o.Key)
	}
	res, err := svc.DeleteObjects(lsProfile, bucket, keys)
	if err != nil {
		t.Fatalf("DeleteObjects: %v", err)
	}
	if res.Deleted != len(keys) || len(res.Errors) > 0 {
		t.Fatalf("batch delete = %+v", res)
	}

	// Single delete + bucket cleanup happens via deferred DeleteBucket.
	if err := svc.DeleteObject(lsProfile, bucket, "copied/big.bin"); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}

	// Bucket list contains ours.
	buckets, err := svc.ListBuckets(lsProfile)
	if err != nil {
		t.Fatalf("ListBuckets: %v", err)
	}
	found := false
	for _, b := range buckets {
		if b.Name == bucket {
			found = true
		}
	}
	if !found {
		t.Fatalf("bucket missing: %v", buckets)
	}
}

func TestLocalStackS3NestedPrefixes(t *testing.T) {
	store := localStackUp(t)
	svc := s3svc.NewService(store)

	nestedBucket := "anyclient-nested-itest"
	drain := func() {
		if list, err := svc.ListObjects(lsProfile, nestedBucket, "", "", 1000); err == nil {
			var keys []string
			for _, o := range list.Objects {
				keys = append(keys, o.Key)
			}
			if len(keys) > 0 {
				_, _ = svc.DeleteObjects(lsProfile, nestedBucket, keys)
			}
		}
		// Ensure deep keys are also removed when delimiter is empty in direct drain.
		for _, pfx := range []string{"l1/l2/l3/l4/", "l1/l2/l3/", "l1/l2/", "l1/"} {
			if list, err := svc.ListObjects(lsProfile, nestedBucket, pfx, "", 1000); err == nil {
				var keys []string
				for _, o := range list.Objects {
					keys = append(keys, o.Key)
				}
				if len(keys) > 0 {
					_, _ = svc.DeleteObjects(lsProfile, nestedBucket, keys)
				}
			}
		}
		_ = svc.DeleteBucket(lsProfile, nestedBucket)
	}
	drain()
	defer drain()

	if err := svc.CreateBucket(lsProfile, nestedBucket, false); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}

	tmp := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(tmp, []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}
	testKeys := []string{
		"l1/f1.txt",
		"l1/l2/f2.txt",
		"l1/l2/l3/f3.txt",
		"l1/l2/l3/l4/f4.txt",
	}
	for _, k := range testKeys {
		if err := svc.PutObject(lsProfile, nestedBucket, k, tmp); err != nil {
			t.Fatalf("PutObject %s: %v", k, err)
		}
	}

	steps := []struct {
		prefix       string
		wantPrefixes []string
		wantObjects  []string
	}{
		{prefix: "", wantPrefixes: []string{"l1/"}, wantObjects: []string{}},
		{prefix: "l1/", wantPrefixes: []string{"l1/l2/"}, wantObjects: []string{"l1/f1.txt"}},
		{prefix: "l1/l2/", wantPrefixes: []string{"l1/l2/l3/"}, wantObjects: []string{"l1/l2/f2.txt"}},
		{prefix: "l1/l2/l3/", wantPrefixes: []string{"l1/l2/l3/l4/"}, wantObjects: []string{"l1/l2/l3/f3.txt"}},
		{prefix: "l1/l2/l3/l4/", wantPrefixes: nil, wantObjects: []string{"l1/l2/l3/l4/f4.txt"}},
	}

	for _, st := range steps {
		res, err := svc.ListObjects(lsProfile, nestedBucket, st.prefix, "", 100)
		if err != nil {
			t.Fatalf("ListObjects(%q): %v", st.prefix, err)
		}
		if len(res.Prefixes) != len(st.wantPrefixes) {
			t.Fatalf("prefix %q: got prefixes %v, want %v", st.prefix, res.Prefixes, st.wantPrefixes)
		}
		for i, wp := range st.wantPrefixes {
			if res.Prefixes[i] != wp {
				t.Fatalf("prefix %q: got prefixes[%d]=%q, want %q", st.prefix, i, res.Prefixes[i], wp)
			}
		}
		if len(res.Objects) != len(st.wantObjects) {
			t.Fatalf("prefix %q: got %d objects (%+v), want %v", st.prefix, len(res.Objects), res.Objects, st.wantObjects)
		}
		for i, wo := range st.wantObjects {
			if res.Objects[i].Key != wo {
				t.Fatalf("prefix %q: got objects[%d]=%q, want %q", st.prefix, i, res.Objects[i].Key, wo)
			}
		}
	}
}

func fmtInt(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(b[pos:])
}
