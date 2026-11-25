package s3svc_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/brein/awstool/internal/profile"
	"github.com/brein/awstool/internal/s3svc"
)

// TestRealAWSMinimalSubset runs the smallest real-AWS S3 loop (create temp
// bucket, put/get a small object, delete object, delete bucket) when
// AWSTOOL_REAL_AWS=1 is set.
func TestRealAWSMinimalSubset(t *testing.T) {
	if os.Getenv("AWSTOOL_REAL_AWS") != "1" {
		t.Skip("set AWSTOOL_REAL_AWS=1 to run against real AWS")
	}
	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}
	store := profile.NewStoreAt(t.TempDir() + "/config.json")
	if err := store.SaveS3(profile.AWSConn{Name: "real", EndpointURL: "", Region: region}); err != nil {
		t.Fatal(err)
	}
	svc := s3svc.NewService(store)

	bucket := fmt.Sprintf("awstool-real-check-%d", os.Getpid())
	cleanup := func() { _ = svc.DeleteBucket("real", bucket) }
	cleanup()
	defer cleanup()

	if err := svc.CreateBucket("real", bucket, false); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	src := filepath.Join(t.TempDir(), "probe.txt")
	if err := os.WriteFile(src, []byte("hello real aws"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := svc.PutObject("real", bucket, "probe/probe.txt", src); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	dst := filepath.Join(t.TempDir(), "out.txt")
	if err := svc.DownloadObject("real", bucket, "probe/probe.txt", dst); err != nil {
		t.Fatalf("DownloadObject: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "hello real aws" {
		t.Fatalf("content mismatch: %v %q", err, data)
	}
	res, err := svc.DeleteObjects("real", bucket, []string{"probe/probe.txt"})
	if err != nil || res.Deleted != 1 {
		t.Fatalf("DeleteObjects: %v %+v", err, res)
	}
	fmt.Println("real AWS S3 minimal subset OK")
}
