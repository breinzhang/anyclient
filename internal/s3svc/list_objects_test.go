package s3svc_test

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/brein/awstool/internal/profile"
	"github.com/brein/awstool/internal/s3svc"
)

func TestListObjectsLargeDirectoryFirstPage(t *testing.T) {
	const total = 1205
	const apiLimit = 1000
	type item struct {
		isPrefix bool
		value    string
	}
	items := make([]item, total)
	items[0] = item{value: "large/0000-\x01.txt"}
	for i := 1; i < total; i++ {
		if i%3 == 0 {
			items[i] = item{isPrefix: true, value: fmt.Sprintf("large/dir-%04d/", i)}
		} else {
			items[i] = item{value: fmt.Sprintf("large/%04d.txt", i)}
		}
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
		for _, it := range items[start:end] {
			val := it.value
			if encoded {
				val = url.PathEscape(val)
			}
			if it.isPrefix {
				fmt.Fprintf(&body, "<CommonPrefixes><Prefix>%s</Prefix></CommonPrefixes>", val)
			} else {
				fmt.Fprintf(&body, "<Contents><Key>%s</Key></Contents>", val)
			}
		}
		body.WriteString("</ListBucketResult>")
		_, _ = io.WriteString(w, body.String())
	})

	first, err := service.ListObjects("test", "bucket", "large/", "", 50)
	if err != nil || len(first.Objects)+len(first.Prefixes) != 50 || first.Objects[0].Key != items[0].value || first.NextToken == "" {
		t.Fatalf("initial directory load: got %d objects + %d prefixes, cursor %q, error %v", len(first.Objects), len(first.Prefixes), first.NextToken, err)
	}
	first, err = service.ListObjects("test", "bucket", "large/", "", total)
	if err != nil || len(first.Objects)+len(first.Prefixes) != apiLimit || first.NextToken == "" {
		t.Fatalf("oversized page request: got %d objects + %d prefixes, cursor %q, error %v", len(first.Objects), len(first.Prefixes), first.NextToken, err)
	}
	last, err := service.ListObjects("test", "bucket", "large/", first.NextToken, total)
	if err != nil || len(last.Objects)+len(last.Prefixes) != total-apiLimit || last.NextToken != "" {
		t.Fatalf("last page: got %d objects + %d prefixes, cursor %q, error %v", len(last.Objects), len(last.Prefixes), last.NextToken, err)
	}
	if got := len(first.Objects) + len(last.Objects) + len(first.Prefixes) + len(last.Prefixes); got != total {
		t.Fatalf("combined count = %d, want %d", got, total)
	}
}

func TestListObjectsAggregatesShortPages(t *testing.T) {
	type entry struct {
		isPrefix bool
		value    string
		rawURL   string
	}
	// 65 valid entries: alternating files and prefixes, plus a zero-byte folder placeholder in round 1.
	entries := make([]entry, 0, 65)
	for i := range 32 {
		f := fmt.Sprintf("large/file-%02d.txt", i)
		d := fmt.Sprintf("large/subdir-%02d/", i)
		entries = append(entries,
			entry{isPrefix: false, value: f, rawURL: url.PathEscape(f)},
			entry{isPrefix: true, value: d, rawURL: url.PathEscape(d)},
		)
	}
	// Final entry contains \x01 so without encoding-type=url it triggers an XML syntax error and falls back to URL encoding.
	entries = append(entries, entry{
		isPrefix: false,
		value:    "large/z\x01++%2F.txt",
		rawURL:   "large%2Fz%01%2B+%252F.txt",
	})

	service := listObjectsTestService(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("list-type") != "2" || query.Get("delimiter") != "/" {
			t.Errorf("unexpected list query: %s", r.URL.RawQuery)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if query.Get("prefix") == "large/z" && query.Get("continuation-token") == "" {
			// Some compatible endpoints return unencoded keys without EncodingType.
			_, _ = io.WriteString(w, `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>large/z%2F.txt</Key></Contents></ListBucketResult>`)
			return
		}
		if query.Get("prefix") != "large/" {
			t.Errorf("unexpected prefix: %s", r.URL.RawQuery)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		maxKeys, _ := strconv.Atoi(query.Get("max-keys"))
		start := 0
		if tok := query.Get("continuation-token"); tok != "" {
			if _, err := fmt.Sscanf(tok, "tok-%d", &start); err != nil || start < 0 || start >= len(entries) {
				t.Errorf("unexpected continuation token: %q", tok)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		// Simulate S3 returning at most 20 items per HTTP response while IsTruncated=true.
		count := min(20, maxKeys, len(entries)-start)
		end := start + count
		encoded := query.Get("encoding-type") == "url"
		var body strings.Builder
		fmt.Fprintf(&body, `<ListBucketResult><IsTruncated>%t</IsTruncated>`, end < len(entries))
		if encoded {
			body.WriteString(`<EncodingType>url</EncodingType>`)
		}
		if end < len(entries) {
			fmt.Fprintf(&body, `<NextContinuationToken>tok-%d</NextContinuationToken>`, end)
		}
		if start == 0 {
			// Include the zero-byte directory placeholder on the first round.
			placeholder := "large/"
			if encoded {
				placeholder = url.PathEscape(placeholder)
			}
			fmt.Fprintf(&body, `<Contents><Key>%s</Key><Size>0</Size></Contents>`, placeholder)
		}
		for _, e := range entries[start:end] {
			val := e.value
			if encoded {
				val = e.rawURL
			}
			if e.isPrefix {
				fmt.Fprintf(&body, `<CommonPrefixes><Prefix>%s</Prefix></CommonPrefixes>`, val)
			} else {
				fmt.Fprintf(&body, `<Contents><Key>%s</Key><Size>12</Size></Contents>`, val)
			}
		}
		// Add a Chinese folder in the final batch.
		if end == len(entries) {
			zh := "large/子 目录/"
			if encoded {
				zh = "large%2F%E5%AD%90%20%E7%9B%AE%E5%BD%95%2F"
			}
			fmt.Fprintf(&body, `<CommonPrefixes><Prefix>%s</Prefix></CommonPrefixes>`, zh)
		}
		body.WriteString(`</ListBucketResult>`)
		_, _ = io.WriteString(w, body.String())
	})

	first, err := service.ListObjects("test", "bucket", "large/", "", 50)
	if err != nil || len(first.Objects)+len(first.Prefixes) != 50 || first.NextToken == "" {
		t.Fatalf("first page: objects=%d prefixes=%d next=%q err=%v", len(first.Objects), len(first.Prefixes), first.NextToken, err)
	}
	for _, o := range first.Objects {
		if o.Key == "large/" {
			t.Fatalf("directory placeholder should have been skipped")
		}
	}

	second, err := service.ListObjects("test", "bucket", "large/", first.NextToken, 50)
	if err != nil || len(second.Objects)+len(second.Prefixes) != 16 || second.NextToken != "" {
		t.Fatalf("second page: objects=%d prefixes=%d next=%q err=%v", len(second.Objects), len(second.Prefixes), second.NextToken, err)
	}
	if second.Objects[len(second.Objects)-1].Key != "large/z\x01++%2F.txt" ||
		second.Prefixes[len(second.Prefixes)-1] != "large/子 目录/" {
		t.Fatalf("decoded special entries = %+v", second)
	}

	// Re-fetching page 2 using page 1 NextToken produces the identical second page.
	back, err := service.ListObjects("test", "bucket", "large/", first.NextToken, 50)
	if err != nil || len(back.Objects) != len(second.Objects) || len(back.Prefixes) != len(second.Prefixes) {
		t.Fatalf("revisit page 2 = %+v, %v", back, err)
	}

	filtered, err := service.ListObjects("test", "bucket", "large/z", "", 50)
	if err != nil || len(filtered.Objects) != 1 || filtered.Objects[0].Key != "large/z%2F.txt" {
		t.Fatalf("filtered page: %+v, %v", filtered, err)
	}
}

func TestListObjectsReusesClientUntilConnChanges(t *testing.T) {
	var s1NewConns atomic.Int32
	s1 := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>from-s1.txt</Key></Contents></ListBucketResult>`)
	}))
	s1.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			s1NewConns.Add(1)
		}
	}
	s1.Start()
	t.Cleanup(s1.Close)

	s2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>from-s2.txt</Key></Contents></ListBucketResult>`)
	}))
	t.Cleanup(s2.Close)

	store := profile.NewStoreAt(filepath.Join(t.TempDir(), "config.json"))
	conn := profile.AWSConn{
		Name: "test", EndpointURL: s1.URL, Region: "us-east-1", PathStyle: true,
		AccessKeyID: "test", SecretAccessKey: "test",
	}
	if err := store.SaveS3(conn); err != nil {
		t.Fatal(err)
	}
	svc := s3svc.NewService(store)

	for range 3 {
		res, err := svc.ListObjects("test", "bucket", "", "", 50)
		if err != nil || len(res.Objects) != 1 || res.Objects[0].Key != "from-s1.txt" {
			t.Fatalf("s1 list = %+v, %v", res, err)
		}
	}
	if got := s1NewConns.Load(); got != 1 {
		t.Fatalf("expected 1 reused TCP connection across 3 calls, got %d", got)
	}

	conn.EndpointURL = s2.URL
	if err := store.SaveS3(conn); err != nil {
		t.Fatal(err)
	}
	res, err := svc.ListObjects("test", "bucket", "", "", 50)
	if err != nil || len(res.Objects) != 1 || res.Objects[0].Key != "from-s2.txt" {
		t.Fatalf("s2 list after config update = %+v, %v", res, err)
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
