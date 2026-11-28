package ddb_test

import (
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/brein/awstool/internal/ddb"
	"github.com/brein/awstool/internal/itemedit"
	"github.com/brein/awstool/internal/profile"
)

const (
	lsProfile = "ls-test"
	lsURL     = "http://localhost:4566"
	table     = "anyclient-itest"
)

func localStackUp(t *testing.T) *profile.Store {
	t.Helper()
	conn, err := net.DialTimeout("tcp", "localhost:4566", time.Second)
	if err != nil {
		t.Skip("LocalStack not running on :4566")
	}
	_ = conn.Close()

	store := profile.NewStoreAt(t.TempDir() + "/config.json")
	if err := store.SaveDynamoDB(profile.AWSConn{
		Name:         lsProfile,
		EndpointURL:  lsURL,
		Region:       "us-east-1",
		IsLocalStack: true,
	}); err != nil {
		t.Fatal(err)
	}
	return store
}

func keyItem(id string) map[string]any {
	return map[string]any{
		"id": map[string]any{"S": id},
		"ts": map[string]any{"N": "1"},
	}
}

func TestLocalStackLifecycle(t *testing.T) {
	store := localStackUp(t)
	svc := ddb.NewService(store)

	// Probe the connection with the service-native path (ListTables).
	if _, err := svc.TestConn(profile.AWSConn{
		Name: lsProfile, EndpointURL: lsURL, Region: "us-east-1", IsLocalStack: true,
	}); err != nil {
		t.Fatalf("TestConn: %v", err)
	}

	cleanup := func() { _ = svc.DeleteTable(lsProfile, table) }
	cleanup()
	defer cleanup()

	// Create table with hash+range and one GSI.
	info, err := svc.CreateTable(lsProfile, table,
		ddb.KeyAttr{Name: "id", Type: "S"},
		&ddb.KeyAttr{Name: "ts", Type: "N"},
		"PAY_PER_REQUEST", 0, 0,
		[]ddb.GsiSpec{{Name: "byOwner", HashKey: ddb.KeyAttr{Name: "owner", Type: "S"}}},
	)
	if err != nil {
		t.Fatalf("CreateTable: %v", err)
	}
	if info.Status != "ACTIVE" || info.HashKey.Name != "id" || info.RangeKey == nil {
		t.Fatalf("table info = %+v", info)
	}

	// Put an item covering all 10 types.
	full, err := itemedit.ParseDynamoItem([]byte(`{
		"id": {"S": "rich"}, "ts": {"N": "4"},
		"s": {"S": "str"}, "n": {"N": "35"}, "b": {"B": "AQID"},
		"bool": {"BOOL": true}, "nul": {"NULL": true},
		"l": {"L": [{"S": "x"}, {"M": {"deep": {"N": "1"}}}]},
		"m": {"M": {"inner": {"L": [{"N": "1"},{"N": "2"}]}}},
		"ss": {"SS": ["a","b"]}, "ns": {"NS": ["1","2"]}, "bs": {"BS": ["AQ==","Ag=="]},
		"owner": {"S": "team1"}
	}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := svc.PutItem(lsProfile, table, full); err != nil {
		t.Fatalf("PutItem: %v", err)
	}

	// Get + validate round trip.
	got, err := svc.GetItem(lsProfile, table, map[string]any{
		"id": map[string]any{"S": "rich"}, "ts": map[string]any{"N": "4"},
	})
	if err != nil {
		t.Fatalf("GetItem: %v", err)
	}
	if got["bs"] == nil || got["m"] == nil {
		t.Fatalf("item incomplete: %v", got)
	}

	// UpdateItem SET + REMOVE.
	if err := svc.UpdateItem(lsProfile, table, map[string]any{
		"id": map[string]any{"S": "rich"}, "ts": map[string]any{"N": "4"},
	}, []ddb.UpdateOp{
		{Op: "SET", Name: "s", Value: map[string]any{"S": "updated"}},
		{Op: "REMOVE", Name: "nul"},
	}); err != nil {
		t.Fatalf("UpdateItem: %v", err)
	}
	got, _ = svc.GetItem(lsProfile, table, map[string]any{
		"id": map[string]any{"S": "rich"}, "ts": map[string]any{"N": "4"},
	})
	if got["s"].(map[string]any)["S"] != "updated" || got["nul"] != nil {
		t.Fatalf("update not applied: %v", got)
	}

	// Query on base table.
	qr, err := svc.QueryItems(lsProfile, table, "", "id", "S", "rich", "", "", "", "", "", nil, 10, "")
	if err != nil {
		t.Fatalf("QueryItems: %v", err)
	}
	if qr.Count != 1 {
		t.Fatalf("query count = %d", qr.Count)
	}
	// Query the GSI.
	qr, err = svc.QueryItems(lsProfile, table, "byOwner", "owner", "S", "team1", "", "", "", "", "", nil, 10, "")
	if err != nil {
		t.Fatalf("QueryItems GSI: %v", err)
	}
	if qr.Count != 1 {
		t.Fatalf("GSI count = %d", qr.Count)
	}

	// Scan pagination.
	sr, err := svc.ScanItems(lsProfile, table, "", nil, 1, "")
	if err != nil {
		t.Fatalf("ScanItems: %v", err)
	}
	if sr.Count != 1 || sr.NextToken == "" {
		t.Fatalf("page1 = %+v", sr)
	}
	sr2, err := svc.ScanItems(lsProfile, table, "", nil, 1, sr.NextToken)
	if err != nil {
		t.Fatalf("ScanItems page2: %v", err)
	}
	_ = sr2

	// Batch write 1000 items.
	var puts []map[string]any
	for i := 0; i < 1000; i++ {
		puts = append(puts, map[string]any{
			"id": map[string]any{"S": fmt.Sprintf("bulk-%04d", i)},
			"ts": map[string]any{"N": "1"},
		})
	}
	res, err := svc.BatchWriteItems(lsProfile, table, puts, nil)
	if err != nil {
		t.Fatalf("BatchWriteItems: %v", err)
	}
	if res.Processed != 1000 || len(res.Unprocessed) > 0 {
		t.Fatalf("batch write = %+v", res)
	}

	// Scan until we've seen >= 1001 items.
	seen := 0
	token := ""
	for {
		page, err := svc.ScanItems(lsProfile, table, "", nil, 500, token)
		if err != nil {
			t.Fatalf("Scan bulk: %v", err)
		}
		seen += int(page.Count)
		if page.NextToken == "" {
			break
		}
		token = page.NextToken
	}
	if seen != 1001 {
		t.Fatalf("seen = %d, want 1001", seen)
	}

	// Batch delete 500.
	var dels []map[string]any
	for i := 0; i < 500; i++ {
		dels = append(dels, keyItem(fmt.Sprintf("bulk-%04d", i)))
	}
	res, err = svc.BatchWriteItems(lsProfile, table, nil, dels)
	if err != nil {
		t.Fatalf("BatchWriteItems delete: %v", err)
	}
	if res.Processed != 500 {
		t.Fatalf("batch delete = %+v", res)
	}

	// Batch get 10.
	var keys []map[string]any
	for i := 500; i < 510; i++ {
		keys = append(keys, keyItem(fmt.Sprintf("bulk-%04d", i)))
	}
	bg, err := svc.BatchGetItems(lsProfile, table, keys)
	if err != nil {
		t.Fatalf("BatchGetItems: %v", err)
	}
	if len(bg.Items) != 10 || len(bg.MissingKeys) != 0 {
		t.Fatalf("batch get = %+v", bg)
	}

	// DeleteItem.
	if err := svc.DeleteItem(lsProfile, table, keyItem("bulk-0500")); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}

	// ListTables includes ours.
	tables, err := svc.ListTables(lsProfile)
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
		t.Fatalf("table missing from ListTables: %v", tables)
	}
}
