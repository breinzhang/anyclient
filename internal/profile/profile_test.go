package profile_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/brein/awstool/internal/profile"
)

func newStore(t *testing.T) *profile.Store {
	t.Helper()
	return profile.NewStoreAt(filepath.Join(t.TempDir(), "config.json"))
}

func TestAWSConnCRUD(t *testing.T) {
	store := newStore(t)

	if err := store.SaveDynamoDB(profile.AWSConn{Name: "ls", EndpointURL: "http://localhost:4566", IsLocalStack: true}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := store.SaveS3(profile.AWSConn{Name: "minio", EndpointURL: "http://localhost:9000", PathStyle: true}); err != nil {
		t.Fatalf("save: %v", err)
	}

	ddb, err := store.ListDynamoDB()
	if err != nil || len(ddb) != 1 || ddb[0].Name != "ls" {
		t.Fatalf("ListDynamoDB = %v, %v", ddb, err)
	}
	// service lists must be independent: the DDB save must not leak into S3
	s3, err := store.ListS3()
	if err != nil || len(s3) != 1 || s3[0].Name != "minio" || !s3[0].PathStyle {
		t.Fatalf("ListS3 = %v, %v", s3, err)
	}

	if err := store.ActivateDynamoDB("ls"); err != nil {
		t.Fatalf("activate: %v", err)
	}
	active, err := store.ActiveDynamoDB()
	if err != nil || active.EndpointURL != "http://localhost:4566" {
		t.Fatalf("ActiveDynamoDB = %+v, %v", active, err)
	}
	if _, err := store.ActiveS3(); err == nil {
		t.Fatal("ActiveS3 should fail before activation")
	}

	// upsert replaces by name
	if err := store.SaveDynamoDB(profile.AWSConn{Name: "ls", EndpointURL: "http://127.0.0.1:4566", IsLocalStack: true}); err != nil {
		t.Fatalf("resave: %v", err)
	}
	got, err := store.GetDynamoDB("ls")
	if err != nil || got.EndpointURL != "http://127.0.0.1:4566" {
		t.Fatalf("GetDynamoDB = %+v, %v", got, err)
	}

	// delete clears active selection
	if err := store.DeleteDynamoDB("ls"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.ActiveDynamoDB(); err == nil {
		t.Fatal("ActiveDynamoDB should fail after delete")
	}
	if err := store.SaveDynamoDB(profile.AWSConn{EndpointURL: "x"}); err == nil {
		t.Fatal("empty name should be rejected")
	}
}

func TestRedisConnCRUD(t *testing.T) {
	store := newStore(t)

	if err := store.SaveRedis(profile.RedisConn{Name: "local"}); err == nil {
		t.Fatal("empty addrs should be rejected")
	}
	c := profile.RedisConn{Name: "local", Addrs: []string{"127.0.0.1:6379"}, Cluster: true}
	if err := store.SaveRedis(c); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := store.ActivateRedis("local"); err != nil {
		t.Fatalf("activate: %v", err)
	}
	got, err := store.ActiveRedis()
	if err != nil || !got.Cluster || got.Addrs[0] != "127.0.0.1:6379" {
		t.Fatalf("ActiveRedis = %+v, %v", got, err)
	}
	if err := store.DeleteRedis("local"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.ActiveRedis(); err == nil {
		t.Fatal("ActiveRedis should fail after delete")
	}
}

func TestMySQLConnCRUD(t *testing.T) {
	store := newStore(t)

	if err := store.SaveMySQL(profile.MySQLConn{Name: "bad-host", Username: "root"}); err == nil {
		t.Fatal("empty host should be rejected")
	}
	if err := store.SaveMySQL(profile.MySQLConn{Name: "bad-user", Host: "127.0.0.1"}); err == nil {
		t.Fatal("empty username should be rejected")
	}
	if err := store.SaveMySQL(profile.MySQLConn{Name: "bad-iam", Host: "db.cluster.rds.amazonaws.com", Username: "iam_user", IsAurora: true, AuthMode: "iam"}); err == nil {
		t.Fatal("IAM auth without region or profile should be rejected")
	}

	c := profile.MySQLConn{
		Name:       "aurora-prod",
		Host:       "prod.cluster-abc.us-east-1.rds.amazonaws.com",
		ReaderHost: "prod.cluster-ro-abc.us-east-1.rds.amazonaws.com",
		Username:   "app_user",
		IsAurora:   true,
		AuthMode:   "iam",
		Region:     "us-east-1",
		TLSMode:    "aws-rds",
	}
	if err := store.SaveMySQL(c); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := store.ActivateMySQL("aurora-prod"); err != nil {
		t.Fatalf("activate: %v", err)
	}
	got, err := store.ActiveMySQL()
	if err != nil || got.Port != 3306 || !got.IsAurora || got.ReaderHost == "" || got.AuthMode != "iam" {
		t.Fatalf("ActiveMySQL = %+v, %v", got, err)
	}
	if err := store.DeleteMySQL("aurora-prod"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.ActiveMySQL(); err == nil {
		t.Fatal("ActiveMySQL should fail after delete")
	}
}

func TestLegacyMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	legacy := map[string]any{
		"active": "ls",
		"profiles": []map[string]any{
			{
				"name":         "ls",
				"endpointURL":  "http://localhost:4566",
				"region":       "us-east-1",
				"accessKeyID":  "test",
				"secretAccess": "test",
				"isLocalStack": true,
				"pathStyle":    true,
			},
		},
	}
	data, _ := json.Marshal(legacy)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	store := profile.NewStoreAt(path)
	ddb, err := store.ListDynamoDB()
	if err != nil || len(ddb) != 1 || ddb[0].Name != "ls" || ddb[0].EndpointURL != "http://localhost:4566" {
		t.Fatalf("migrated DDB = %v, %v", ddb, err)
	}
	s3, err := store.ListS3()
	if err != nil || len(s3) != 1 || !s3[0].PathStyle {
		t.Fatalf("migrated S3 = %v, %v", s3, err)
	}
	// legacy active profile activates both services
	da, err := store.ActiveDynamoDB()
	if err != nil || da.Name != "ls" {
		t.Fatalf("active DDB = %+v, %v", da, err)
	}
	sa, err := store.ActiveS3()
	if err != nil || sa.Name != "ls" {
		t.Fatalf("active S3 = %+v, %v", sa, err)
	}

	// migration is persisted: the legacy keys are gone after rewrite
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if _, has := doc["profiles"]; has {
		t.Fatalf("legacy profiles key should be removed, doc = %v", doc)
	}
}

func TestNewStoreAdoptsLegacyDir(t *testing.T) {
	for _, legacyName := range []string{"localdevtool", "awstool"} {
		t.Run(legacyName, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			t.Setenv("AppData", filepath.Join(home, "AppData", "Roaming"))
			configRoot, err := os.UserConfigDir()
			if err != nil {
				t.Fatal(err)
			}
			legacyDir := filepath.Join(configRoot, legacyName)
			if err := os.MkdirAll(legacyDir, 0o700); err != nil {
				t.Fatal(err)
			}
			legacyData := []byte(`{"profiles":[{"name":"old","endpointURL":"http://localhost:4566","isLocalStack":true}]}`)
			if err := os.WriteFile(filepath.Join(legacyDir, "config.json"), legacyData, 0o600); err != nil {
				t.Fatal(err)
			}

			store, err := profile.NewStore()
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Base(filepath.Dir(store.Path())) != "anyclient" {
				t.Fatalf("store path = %q, want under anyclient", store.Path())
			}
			conns, err := store.ListDynamoDB()
			if err != nil || len(conns) != 1 || conns[0].Name != "old" {
				t.Fatalf("adopted conns = %v, %v", conns, err)
			}
			// legacy files are removed after adoption
			if _, err := os.Stat(filepath.Join(legacyDir, "config.json")); !os.IsNotExist(err) {
				t.Fatalf("legacy config should be gone, err = %v", err)
			}
		})
	}
}
