package ddb_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/brein/awstool/internal/ddb"
	"github.com/brein/awstool/internal/profile"
)

// TestRealAWSMinimalSubset runs the smallest real-AWS loop (create temp table,
// put/get/delete an item, delete table) against the default AWS credential
// chain when AWSTOOL_REAL_AWS=1 is set. Uses no static credentials so the
// shared-config / env chain applies.
func TestRealAWSMinimalSubset(t *testing.T) {
	if os.Getenv("AWSTOOL_REAL_AWS") != "1" {
		t.Skip("set AWSTOOL_REAL_AWS=1 to run against real AWS")
	}
	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}
	store := profile.NewStoreAt(t.TempDir() + "/config.json")
	if err := store.SaveDynamoDB(profile.AWSConn{Name: "real", EndpointURL: "", Region: region}); err != nil {
		t.Fatal(err)
	}
	svc := ddb.NewService(store)

	table := "awstool-real-check"
	cleanup := func() { _ = svc.DeleteTable("real", table) }
	cleanup()
	defer cleanup()

	_, err := svc.CreateTable("real", table,
		ddb.KeyAttr{Name: "id", Type: "S"},
		nil, "PAY_PER_REQUEST", 0, 0, nil)
	if err != nil {
		t.Fatalf("CreateTable: %v", err)
	}
	item := map[string]any{
		"id": map[string]any{"S": "probe"},
		"v":  map[string]any{"N": "1"},
	}
	if err := svc.PutItem("real", table, item); err != nil {
		t.Fatalf("PutItem: %v", err)
	}
	got, err := svc.GetItem("real", table, map[string]any{
		"id": map[string]any{"S": "probe"},
	})
	if err != nil {
		t.Fatalf("GetItem: %v", err)
	}
	if got["id"].(map[string]any)["S"] != "probe" {
		t.Fatalf("unexpected item: %v", got)
	}
	if err := svc.DeleteItem("real", table, map[string]any{
		"id": map[string]any{"S": "probe"},
	}); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	tables, err := svc.ListTables("real")
	if err != nil {
		t.Fatalf("ListTables: %v", err)
	}
	found := false
	for _, tn := range tables {
		if tn == table {
			found = true
		}
	}
	if !found {
		t.Fatalf("temp table missing from ListTables")
	}
	fmt.Println("real AWS DDB minimal subset OK")
}
