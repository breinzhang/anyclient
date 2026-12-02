package s3svc_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/brein/awstool/internal/profile"
	"github.com/brein/awstool/internal/s3svc"
)

func TestListObjectsLargeDirectoryFirstPage(t *testing.T) {
	const total = 1205
	const apiLimit = 1000
	keys := make([]string, total)
	keys[0] = "large/0000-\x01.txt"
	for i := 1; i < total; i++ {
		keys[i] = fmt.Sprintf("large/%04d.txt", i)
	}
	service := listObjectsTestService(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("prefix") != "large/" || query.Get("list-type") != "2" || query.Get("delimiter") != "/" {
			t.Errorf("unexpected list query: %s", r.URL.RawQuery)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		limit, _ := strconv.Atoi(query.Get("max-keys"))
		if limit < 1 || limit > apiLimit {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `<Error><Code>InvalidArgument</Code><Message>max-keys must be between 1 and 1000</Message></Error>`)
			return
		}
		start := 0
		if token := query.Get("continuation-token"); token != "" {
			if _, err := fmt.Sscanf(token, "cursor+%d=", &start); err != nil || start < 1 || start >= total {
				t.Errorf("unexpected continuation token: %q", token)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		end := min(start+limit, total)
		encoded := query.Get("encoding-type") == "url"
		var body strings.Builder
		fmt.Fprintf(&body, "<ListBucketResult><IsTruncated>%t</IsTruncated>", end < total)
		if encoded {
			body.WriteString("<EncodingType>url</EncodingType>")
		}
		if end < total {
			fmt.Fprintf(&body, "<NextContinuationToken>cursor+%d=</NextContinuationToken>", end)
		}
		for _, key := range keys[start:end] {
			if encoded {
				key = url.PathEscape(key)
			}
			fmt.Fprintf(&body, "<Contents><Key>%s</Key></Contents>", key)
		}
		body.WriteString("</ListBucketResult>")
		_, _ = io.WriteString(w, body.String())
	})

	first, err := service.ListObjects("test", "bucket", "large/", "", 50)
	if err != nil || len(first.Objects) != 50 || first.Objects[0].Key != keys[0] || first.NextToken == "" {
		t.Fatalf("initial directory load: got %d keys, cursor %q, error %v", len(first.Objects), first.NextToken, err)
	}
	first, err = service.ListObjects("test", "bucket", "large/", "", total)
	if err != nil || len(first.Objects) != apiLimit || first.NextToken == "" {
		t.Fatalf("oversized page request: got %d keys, cursor %q, error %v", len(first.Objects), first.NextToken, err)
	}
	last, err := service.ListObjects("test", "bucket", "large/", first.NextToken, total)
	if err != nil || len(last.Objects) != total-apiLimit || last.NextToken != "" {
		t.Fatalf("last page: got %d keys, cursor %q, error %v", len(last.Objects), last.NextToken, err)
	}
	for i, object := range append(first.Objects, last.Objects...) {
		if object.Key != keys[i] {
			t.Fatalf("key %d: got %q, want %q", i, object.Key, keys[i])
		}
	}
}

func TestListObjectsShortPageAndEncodedKeys(t *testing.T) {
	const token = "cursor+/=%2F"
	var firstPage strings.Builder
	for i := range 20 {
		fmt.Fprintf(&firstPage, "<Contents><Key>large%%2Ffile-%02d</Key></Contents>", i)
	}
	service := listObjectsTestService(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("list-type") != "2" || query.Get("encoding-type") != "url" ||
			query.Get("max-keys") != "50" || query.Get("delimiter") != "/" {
			t.Errorf("unexpected list query: %s", r.URL.RawQuery)
		}
		switch {
		case query.Get("prefix") == "large/" && query.Get("continuation-token") == "":
			_, _ = fmt.Fprintf(w, `<ListBucketResult><EncodingType>url</EncodingType><IsTruncated>true</IsTruncated><NextContinuationToken>%s</NextContinuationToken>%s</ListBucketResult>`, token, firstPage.String())
		case query.Get("prefix") == "large/" && query.Get("continuation-token") == token:
			_, _ = io.WriteString(w, `<ListBucketResult><EncodingType>url</EncodingType><IsTruncated>false</IsTruncated><Contents><Key>large%2Fz%01%2B+%252F.txt</Key></Contents><CommonPrefixes><Prefix>large%2F%E5%AD%90%20%E7%9B%AE%E5%BD%95%2F</Prefix></CommonPrefixes></ListBucketResult>`)
		case query.Get("prefix") == "large/z" && query.Get("continuation-token") == "":
			// Some compatible endpoints return unencoded keys without EncodingType.
			_, _ = io.WriteString(w, `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>large/z%2F.txt</Key></Contents></ListBucketResult>`)
		default:
			t.Errorf("unexpected list query: %s", r.URL.RawQuery)
			w.WriteHeader(http.StatusBadRequest)
		}
	})

	first, err := service.ListObjects("test", "bucket", "large/", "", 50)
	if err != nil || len(first.Objects) != 20 || first.NextToken != token {
		t.Fatalf("first page: %+v, %v", first, err)
	}
	second, err := service.ListObjects("test", "bucket", "large/", first.NextToken, 50)
	if err != nil || len(second.Objects) != 1 || second.Objects[0].Key != "large/z\x01++%2F.txt" ||
		len(second.Prefixes) != 1 || second.Prefixes[0] != "large/子 目录/" || second.NextToken != "" {
		t.Fatalf("second page: %+v, %v", second, err)
	}
	filtered, err := service.ListObjects("test", "bucket", "large/z", "", 50)
	if err != nil || len(filtered.Objects) != 1 || filtered.Objects[0].Key != "large/z%2F.txt" {
		t.Fatalf("filtered page: %+v, %v", filtered, err)
	}
}

func TestListObjectsRejectsInvalidContinuation(t *testing.T) {
	for _, tc := range []struct {
		name, token, nextToken, want string
	}{
		{name: "missing", want: "has no continuation token"},
		{name: "repeated", token: "cursor", nextToken: "cursor", want: "same continuation token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := listObjectsTestService(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = fmt.Fprintf(w, `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>%s</NextContinuationToken></ListBucketResult>`, tc.nextToken)
			})
			_, err := service.ListObjects("test", "bucket", "large/", tc.token, 50)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ListObjects error = %v, want %q", err, tc.want)
			}
		})
	}
}

func listObjectsTestService(t *testing.T, handle http.HandlerFunc) *s3svc.Service {
	t.Helper()
	server := httptest.NewServer(handle)
	t.Cleanup(server.Close)
	store := profile.NewStoreAt(filepath.Join(t.TempDir(), "config.json"))
	if err := store.SaveS3(profile.AWSConn{
		Name: "test", EndpointURL: server.URL, Region: "us-east-1", PathStyle: true,
		AccessKeyID: "test", SecretAccessKey: "test",
	}); err != nil {
		t.Fatal(err)
	}
	return s3svc.NewService(store)
}
