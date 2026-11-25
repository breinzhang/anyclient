package redissvc_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/brein/awstool/internal/profile"
	"github.com/brein/awstool/internal/redissvc"
)

func mustRedisConn(t *testing.T, store *profile.Store, name string) profile.RedisConn {
	t.Helper()
	c, err := store.GetRedis(name)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// newStandaloneStore starts a miniredis standalone server and registers it.
func newStandaloneStore(t *testing.T) (*profile.Store, string, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	store := profile.NewStoreAt(filepath.Join(t.TempDir(), "config.json"))
	conn := profile.RedisConn{Name: "mr", Addrs: []string{mr.Addr()}, DB: 1}
	if err := store.SaveRedis(conn); err != nil {
		t.Fatal(err)
	}
	if err := store.ActivateRedis("mr"); err != nil {
		t.Fatal(err)
	}
	return store, "mr", mr
}

// newClusterStore starts a miniredis in cluster mode and registers it.
func newClusterStore(t *testing.T) (*profile.Store, string, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	store := profile.NewStoreAt(filepath.Join(t.TempDir(), "config.json"))
	conn := profile.RedisConn{Name: "mrc", Addrs: []string{mr.Addr()}, Cluster: true}
	if err := store.SaveRedis(conn); err != nil {
		t.Fatal(err)
	}
	if err := store.ActivateRedis("mrc"); err != nil {
		t.Fatal(err)
	}
	return store, "mrc", mr
}

func TestTestConnStandalone(t *testing.T) {
	store, name, mr := newStandaloneStore(t)
	svc := redissvc.NewService(store)

	res, err := svc.TestConn(mustRedisConn(t, store, name))
	if err != nil {
		t.Fatalf("TestConn: %v", err)
	}
	if res.Mode != "standalone" || res.Addrs[0] != mr.Addr() {
		t.Fatalf("TestConn result = %+v", res)
	}
}

func TestTestConnCluster(t *testing.T) {
	store, name, _ := newClusterStore(t)
	svc := redissvc.NewService(store)

	res, err := svc.TestConn(mustRedisConn(t, store, name))
	if err != nil {
		t.Fatalf("TestConn: %v", err)
	}
	if res.Mode != "cluster" {
		t.Fatalf("mode = %q, want cluster", res.Mode)
	}
}

func TestInfoAndScan(t *testing.T) {
	store, name, mr := newStandaloneStore(t)
	svc := redissvc.NewService(store)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), DB: 1})
	defer func() { _ = rdb.Close() }()

	if err := rdb.Set(context.Background(), "alpha", "1", 0).Err(); err != nil {
		t.Fatal(err)
	}
	if err := rdb.HSet(context.Background(), "beta", "f", "v").Err(); err != nil {
		t.Fatal(err)
	}
	if err := rdb.Expire(context.Background(), "beta", 2*time.Minute).Err(); err != nil {
		t.Fatal(err)
	}

	info, err := svc.Info(name)
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if info.DbSize != 2 {
		t.Fatalf("Info = %+v", info)
	}
	// miniredis returns an empty INFO document; version / memory fields are
	// asserted against a real server in the browser smoke test.

	res, err := svc.ScanKeys(name, "", "0", 10)
	if err != nil {
		t.Fatalf("ScanKeys: %v", err)
	}
	if res.NextCursor != "" || len(res.Keys) != 2 {
		t.Fatalf("ScanKeys = %+v", res)
	}
	if res.Keys[0].Name != "alpha" || res.Keys[0].Type != "string" || res.Keys[0].TTL != -1 {
		t.Fatalf("first key = %+v", res.Keys[0])
	}
	_ = info
	if res.Keys[1].Name != "beta" || res.Keys[1].TTL <= 0 {
		t.Fatalf("second key = %+v", res.Keys[1])
	}

	// pattern filter
	res, err = svc.ScanKeys(name, "al*", "0", 10)
	if err != nil || len(res.Keys) != 1 || res.Keys[0].Name != "alpha" {
		t.Fatalf("pattern scan = %+v, %v", res, err)
	}
}

func TestStringCRUD(t *testing.T) {
	store, name, mr := newStandaloneStore(t)
	svc := redissvc.NewService(store)

	if err := svc.SetString(name, "k", "v1", 0); err != nil {
		t.Fatalf("SetString: %v", err)
	}
	kv, err := svc.GetKey(name, "k")
	if err != nil || kv.Str != "v1" || kv.Type != "string" || kv.Len != 2 {
		t.Fatalf("GetKey = %+v, %v", kv, err)
	}
	// overwrite
	if err := svc.SetString(name, "k", "v2", 60); err != nil {
		t.Fatal(err)
	}
	kv, _ = svc.GetKey(name, "k")
	if kv.Str != "v2" || kv.TTL <= 0 {
		t.Fatalf("after overwrite = %+v", kv)
	}
	// delete
	n, err := svc.DeleteKeys(name, []string{"k", "missing"})
	if err != nil || n != 1 {
		t.Fatalf("DeleteKeys = %d, %v", n, err)
	}
	if kv, _ := svc.GetKey(name, "k"); kv.Type != "none" {
		t.Fatalf("deleted key type = %q", kv.Type)
	}
	_ = mr
}

func TestCollectionCRUD(t *testing.T) {
	store, name, mr := newStandaloneStore(t)
	svc := redissvc.NewService(store)

	// hash
	if err := svc.SetHash(name, "h", map[string]string{"a": "1", "b": "2"}, 0); err != nil {
		t.Fatalf("SetHash: %v", err)
	}
	kv, err := svc.GetKey(name, "h")
	if err != nil || kv.Map["a"] != "1" || kv.Map["b"] != "2" || kv.Len != 2 {
		t.Fatalf("hash GetKey = %+v, %v", kv, err)
	}
	if err := svc.HashSetField(name, "h", "c", "3"); err != nil {
		t.Fatal(err)
	}
	if err := svc.HashDelFields(name, "h", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	kv, _ = svc.GetKey(name, "h")
	if len(kv.Map) != 2 || kv.Map["a"] != "" || kv.Map["c"] != "3" {
		t.Fatalf("hash after field ops = %+v", kv)
	}

	// list
	if err := svc.SetList(name, "l", []string{"x", "y"}, 0); err != nil {
		t.Fatalf("SetList: %v", err)
	}
	kv, _ = svc.GetKey(name, "l")
	if len(kv.List) != 2 || kv.List[0] != "x" || kv.List[1] != "y" {
		t.Fatalf("list GetKey = %+v", kv)
	}

	// set
	if err := svc.SetSet(name, "s", []string{"m2", "m1"}, 0); err != nil {
		t.Fatalf("SetSet: %v", err)
	}
	kv, _ = svc.GetKey(name, "s")
	if len(kv.Set) != 2 || kv.Set[0] != "m1" || kv.Set[1] != "m2" {
		t.Fatalf("set GetKey = %+v (want sorted)", kv)
	}

	// zset
	if err := svc.SetZSet(name, "z", []redissvc.ZItem{
		{Member: "one", Score: 1}, {Member: "two", Score: 2.5},
	}, 0); err != nil {
		t.Fatalf("SetZSet: %v", err)
	}
	kv, _ = svc.GetKey(name, "z")
	if len(kv.ZSet) != 2 || kv.ZSet[0].Member != "one" || kv.ZSet[1].Score != 2.5 {
		t.Fatalf("zset GetKey = %+v", kv)
	}

	// rename keeps the value under the new name
	if err := svc.RenameKey(name, "z", "z2"); err != nil {
		t.Fatalf("RenameKey: %v", err)
	}
	if kv, _ := svc.GetKey(name, "z2"); kv.Len != 2 {
		t.Fatalf("renamed zset = %+v", kv)
	}

	// whole-key rewrite replaces the previous content
	if err := svc.SetList(name, "l", []string{"only"}, 0); err != nil {
		t.Fatal(err)
	}
	kv, _ = svc.GetKey(name, "l")
	if len(kv.List) != 1 || kv.List[0] != "only" {
		t.Fatalf("rewritten list = %+v", kv)
	}
	_ = mr
}

func TestStreamAndTTL(t *testing.T) {
	store, name, mr := newStandaloneStore(t)
	svc := redissvc.NewService(store)

	if err := svc.SetStream(name, "st", []redissvc.StreamEntry{
		{ID: "*", Fields: map[string]string{"k": "v"}},
	}, 0, true); err != nil {
		t.Fatalf("SetStream: %v", err)
	}
	kv, err := svc.GetKey(name, "st")
	if err != nil || kv.Type != "stream" || kv.Len != 1 || kv.Stream[0].Fields["k"] != "v" {
		t.Fatalf("stream GetKey = %+v, %v", kv, err)
	}

	if err := svc.SetTTL(name, "st", 120); err != nil {
		t.Fatalf("SetTTL: %v", err)
	}
	kv, _ = svc.GetKey(name, "st")
	if kv.TTL <= 0 {
		t.Fatalf("ttl = %d", kv.TTL)
	}
	if err := svc.SetTTL(name, "st", 0); err != nil {
		t.Fatalf("persist: %v", err)
	}
	kv, _ = svc.GetKey(name, "st")
	if kv.TTL != -1 {
		t.Fatalf("ttl after persist = %d", kv.TTL)
	}
	_ = mr
}

func TestClusterCRUD(t *testing.T) {
	store, name, _ := newClusterStore(t)
	svc := redissvc.NewService(store)

	if err := svc.SetString(name, "ck", "cv", 0); err != nil {
		t.Fatalf("cluster SetString: %v", err)
	}
	if err := svc.SetHash(name, "ch", map[string]string{"f": "1"}, 0); err != nil {
		t.Fatalf("cluster SetHash: %v", err)
	}
	kv, err := svc.GetKey(name, "ch")
	if err != nil || kv.Map["f"] != "1" {
		t.Fatalf("cluster hash GetKey = %+v, %v", kv, err)
	}
	res, err := svc.ScanKeys(name, "", "0", 10)
	if err != nil || len(res.Keys) != 2 {
		t.Fatalf("cluster ScanKeys = %+v, %v", res, err)
	}
	if n, err := svc.DeleteKeys(name, []string{"ck", "ch"}); err != nil || n != 2 {
		t.Fatalf("cluster DeleteKeys = %d, %v", n, err)
	}
}
