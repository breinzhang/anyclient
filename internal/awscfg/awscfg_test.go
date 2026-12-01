package awscfg_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/credentials/ssocreds"
	"github.com/brein/awstool/internal/awscfg"
	"github.com/brein/awstool/internal/ddb"
	"github.com/brein/awstool/internal/profile"
	"github.com/brein/awstool/internal/s3svc"
)

func TestSSOProfileConnections(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AWS_ACCESS_KEY_ID", "env-key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "env-secret")
	t.Setenv("AWS_REGION", "")
	t.Setenv("AWS_DEFAULT_REGION", "")
	t.Setenv("AWS_IGNORE_CONFIGURED_ENDPOINT_URLS", "false")
	configPath := filepath.Join(home, "config")
	t.Setenv("AWS_CONFIG_FILE", configPath)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(home, "credentials"))
	const config = `[profile dev]
region = us-west-2
sso_session = work
sso_account_id = 123456789012
sso_role_name = Developer

[sso-session work]
sso_region = us-east-2
sso_start_url = https://example.awsapps.com/start
`
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	expiration := time.Now().Add(time.Hour)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/federation/credentials" {
			if r.Header.Get("X-Amz-Sso_Bearer_Token") != "cached-token" ||
				r.URL.Query().Get("account_id") != "123456789012" || r.URL.Query().Get("role_name") != "Developer" {
				t.Error("SSO request did not use the selected account, role and token")
				http.Error(w, "invalid SSO request", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"roleCredentials":{"accessKeyId":"role-key","secretAccessKey":"role-secret","sessionToken":"role-token","expiration":%d}}`, expiration.UnixMilli())
			return
		}
		if auth := r.Header.Get("Authorization"); !strings.Contains(auth, "Credential=role-key/") ||
			!strings.Contains(auth, "/us-west-2/") || r.Header.Get("X-Amz-Security-Token") != "role-token" {
			t.Error("request was not signed with the selected profile's credentials and region")
			http.Error(w, "invalid signature", http.StatusBadRequest)
			return
		}
		switch {
		case r.Header.Get("X-Amz-Target") == "DynamoDB_20120810.ListTables":
			w.Header().Set("Content-Type", "application/x-amz-json-1.0")
			_, _ = io.WriteString(w, `{"TableNames":["dev-table"]}`)
		case r.Method == http.MethodGet && r.URL.Path == "/":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = io.WriteString(w, `<ListAllMyBucketsResult><Buckets><Bucket><Name>dev-bucket</Name></Bucket></Buckets></ListAllMyBucketsResult>`)
		case r.Method == http.MethodPut && r.URL.Path == "/new-bucket":
			body, err := io.ReadAll(r.Body)
			if err != nil || !strings.Contains(string(body), "<LocationConstraint>us-west-2</LocationConstraint>") {
				t.Error("bucket creation did not use the selected profile's region")
				http.Error(w, "invalid location", http.StatusBadRequest)
			}
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	for _, service := range []string{"SSO", "DYNAMODB", "S3"} {
		t.Setenv("AWS_ENDPOINT_URL_"+service, server.URL)
	}

	store := profile.NewStoreAt(filepath.Join(home, "anyclient.json"))
	dynamoService, s3Service := ddb.NewService(store), s3svc.NewService(store)
	conn := profile.AWSConn{Name: "dev-connection", AWSProfile: "dev", PathStyle: true}
	if _, err := dynamoService.TestConn(conn); err == nil || !strings.Contains(err.Error(), "aws sso login --profile") {
		t.Fatalf("TestConn without an SSO session = %v", err)
	}
	cachePath, err := ssocreds.StandardCachedTokenFilepath("work")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o700); err != nil {
		t.Fatal(err)
	}
	session := fmt.Sprintf(`{"accessToken":"cached-token","expiresAt":%q}`, expiration.Format(time.RFC3339))
	if err := os.WriteFile(cachePath, []byte(session), 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := dynamoService.TestConn(conn); err != nil || result.Tables != 1 || result.Region != "us-west-2" {
		t.Fatalf("DynamoDB TestConn = %+v, %v", result, err)
	}
	if result, err := s3Service.TestConn(conn); err != nil || result.Buckets != 1 || result.Region != "us-west-2" {
		t.Fatalf("S3 TestConn = %+v, %v", result, err)
	}
	if err := store.SaveDynamoDB(conn); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveS3(conn); err != nil {
		t.Fatal(err)
	}
	if tables, err := dynamoService.ListTables(conn.Name); err != nil || !slices.Equal(tables, []string{"dev-table"}) {
		t.Fatalf("ListTables = %v, %v", tables, err)
	}
	if buckets, err := s3Service.ListBuckets(conn.Name); err != nil || len(buckets) != 1 || buckets[0].Name != "dev-bucket" {
		t.Fatalf("ListBuckets = %v, %v", buckets, err)
	}
	if err := s3Service.CreateBucket(conn.Name, "new-bucket", false); err != nil {
		t.Fatal(err)
	}
	conn.Region = "ap-southeast-1"
	if cfg, err := awscfg.Build(t.Context(), conn); err != nil || cfg.Region != conn.Region {
		t.Fatalf("profile region override = %q, %v", cfg.Region, err)
	}
}
