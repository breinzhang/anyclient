// Package redissvc implements the Redis Wails service: key browsing (SCAN),
// per-type values and CRUD across string / hash / list / set / zset / stream,
// for standalone and cluster connections.
package redissvc

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/brein/awstool/internal/profile"
)

// KeyInfo is one row of the key list.
type KeyInfo struct {
	Name string `json:"name"`
	Type string `json:"type"`
	TTL  int64  `json:"ttl"` // seconds; -1 no expiry, -2 missing
}

// ScanResult is one SCAN page.
type ScanResult struct {
	Keys       []KeyInfo `json:"keys"`
	NextCursor string    `json:"nextCursor,omitempty"` // "0" means exhausted
}

// ZItem is one sorted-set member with its score.
type ZItem struct {
	Member string  `json:"member"`
	Score  float64 `json:"score"`
}

// StreamEntry is one stream record.
type StreamEntry struct {
	ID     string            `json:"id"`
	Fields map[string]string `json:"fields"`
}

// KeyValue is the per-type projection returned by GetKey; exactly one of the
// value fields is populated based on Type.
type KeyValue struct {
	Key    string            `json:"key"`
	Type   string            `json:"type"`
	TTL    int64             `json:"ttl"`
	Len    int64             `json:"len"`
	Str    string            `json:"str,omitempty"`
	Map    map[string]string `json:"map,omitempty"`
	List   []string          `json:"list,omitempty"`
	Set    []string          `json:"set,omitempty"`
	ZSet   []ZItem           `json:"zset,omitempty"`
	Stream []StreamEntry     `json:"stream,omitempty"`
}

// ConnTestResult reports a successful TestConn probe.
type ConnTestResult struct {
	Addrs     []string `json:"addrs"`
	Mode      string   `json:"mode"` // cluster | standalone
	Version   string   `json:"version"`
	DbSize    int64    `json:"dbSize"`
	Nodes     []string `json:"nodes,omitempty"`
	ElapsedMs int64    `json:"elapsedMs"`
}

// RedisInfo is the overview panel data of the active connection.
type RedisInfo struct {
	Mode       string   `json:"mode"`
	Version    string   `json:"version"`
	DbSize     int64    `json:"dbSize"`
	UsedMemory string   `json:"usedMemory"`
	Nodes      []string `json:"nodes,omitempty"`
}

// Service is the Wails service for Redis operations.
type Service struct {
	store *profile.Store
}

// NewService wires the service to the profile store.
func NewService(store *profile.Store) *Service { return &Service{store: store} }

// client builds a universal client (standalone or cluster) from a connection.
func clientFor(c profile.RedisConn) (goredis.UniversalClient, error) {
	if len(c.Addrs) == 0 || c.Addrs[0] == "" {
		return nil, fmt.Errorf("connection %q has no address", c.Name)
	}
	if c.Cluster {
		return goredis.NewClusterClient(&goredis.ClusterOptions{
			Addrs:    c.Addrs,
			Username: c.Username,
			Password: c.Password,
		}), nil
	}
	return goredis.NewClient(&goredis.Options{
		Addr:     c.Addrs[0],
		Username: c.Username,
		Password: c.Password,
		DB:       c.DB,
	}), nil
}

func (s *Service) client(connName string) (goredis.UniversalClient, error) {
	c, err := s.store.GetRedis(connName)
	if err != nil {
		return nil, err
	}
	return clientFor(c)
}

// probe connects, verifies PING and collects mode / version / node data.
func probe(ctx context.Context, c profile.RedisConn) (ConnTestResult, error) {
	client, err := clientFor(c)
	if err != nil {
		return ConnTestResult{}, err
	}
	defer func() { _ = client.Close() }()

	start := time.Now()
	if err := client.Ping(ctx).Err(); err != nil {
		return ConnTestResult{}, err
	}
	res := ConnTestResult{
		Addrs:     c.Addrs,
		Mode:      "standalone",
		ElapsedMs: time.Since(start).Milliseconds(),
	}
	info, err := client.Info(ctx, "server").Result()
	if err == nil {
		res.Version = infoField(info, "redis_version")
	}
	if c.Cluster {
		res.Mode = "cluster"
		res.Nodes = clusterNodes(ctx, client)
	} else {
		res.Nodes = []string{c.Addrs[0]}
	}
	res.DbSize, _ = client.DBSize(ctx).Result()
	return res, nil
}

// TestConn probes a connection with PING + INFO. Cluster mode additionally
// reports the master nodes.
func (s *Service) TestConn(c profile.RedisConn) (ConnTestResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return probe(ctx, c)
}

// Info returns overview data for the given connection.
func (s *Service) Info(connName string) (RedisInfo, error) {
	c, err := s.store.GetRedis(connName)
	if err != nil {
		return RedisInfo{}, err
	}
	res, err := probe(context.Background(), c)
	if err != nil {
		return RedisInfo{}, err
	}
	info := RedisInfo{
		Mode:    res.Mode,
		Version: res.Version,
		DbSize:  res.DbSize,
		Nodes:   res.Nodes,
	}
	client, err := s.client(connName)
	if err != nil {
		return RedisInfo{}, err
	}
	defer func() { _ = client.Close() }()
	mem, err := client.Info(context.Background(), "memory").Result()
	if err == nil {
		info.UsedMemory = infoField(mem, "used_memory_human")
	}
	return info, nil
}

// ScanKeys returns one SCAN page of keys with type and TTL. Pattern is a
// glob ("" or "*" = all); pass back NextCursor to fetch the next page.
func (s *Service) ScanKeys(connName, pattern, cursor string, count int32) (ScanResult, error) {
	client, err := s.client(connName)
	if err != nil {
		return ScanResult{}, err
	}
	defer func() { _ = client.Close() }()
	ctx := context.Background()
	if pattern == "" {
		pattern = "*"
	}
	if cursor == "" {
		cursor = "0"
	}
	keys, next, err := client.Scan(ctx, parseCursor(cursor), pattern, int64(count)).Result()
	if err != nil {
		return ScanResult{}, err
	}
	sort.Strings(keys)
	res := ScanResult{Keys: make([]KeyInfo, 0, len(keys))}
	if len(keys) > 0 {
		pipe := client.Pipeline()
		typeCmds := make([]*goredis.StatusCmd, len(keys))
		ttlCmds := make([]*goredis.DurationCmd, len(keys))
		for i, k := range keys {
			typeCmds[i] = pipe.Type(ctx, k)
			ttlCmds[i] = pipe.TTL(ctx, k)
		}
		if _, err := pipe.Exec(ctx); err != nil && err != goredis.Nil {
			return ScanResult{}, err
		}
		for i, k := range keys {
			keyType := "string"
			if v, err := typeCmds[i].Result(); err == nil {
				keyType = v
			}
			ttl, _ := ttlCmds[i].Result()
			res.Keys = append(res.Keys, KeyInfo{Name: k, Type: keyType, TTL: ttlSeconds(ttl)})
		}
	}
	if next != 0 {
		res.NextCursor = strconv.FormatUint(next, 10)
	}
	return res, nil
}

// GetKey loads one key's value according to its type.
func (s *Service) GetKey(connName, key string) (KeyValue, error) {
	client, err := s.client(connName)
	if err != nil {
		return KeyValue{}, err
	}
	defer func() { _ = client.Close() }()
	ctx := context.Background()

	keyType, err := client.Type(ctx, key).Result()
	if err != nil {
		return KeyValue{}, err
	}
	kv := KeyValue{Key: key, Type: keyType}
	if keyType == "none" {
		kv.TTL = -2
		return kv, nil
	}
	ttl, err := client.TTL(ctx, key).Result()
	if err != nil {
		return KeyValue{}, err
	}
	kv.TTL = ttlSeconds(ttl)

	switch keyType {
	case "string":
		kv.Str, err = client.Get(ctx, key).Result()
		kv.Len = int64(len(kv.Str))
	case "hash":
		kv.Map, err = client.HGetAll(ctx, key).Result()
		kv.Len = int64(len(kv.Map))
	case "list":
		kv.List, err = client.LRange(ctx, key, 0, -1).Result()
		kv.Len = int64(len(kv.List))
	case "set":
		kv.Set, err = client.SMembers(ctx, key).Result()
		sort.Strings(kv.Set)
		kv.Len = int64(len(kv.Set))
	case "zset":
		members, zerr := client.ZRangeWithScores(ctx, key, 0, -1).Result()
		if zerr != nil {
			err = zerr
			break
		}
		kv.ZSet = make([]ZItem, 0, len(members))
		for _, m := range members {
			member, _ := m.Member.(string)
			kv.ZSet = append(kv.ZSet, ZItem{Member: member, Score: m.Score})
		}
		kv.Len = int64(len(kv.ZSet))
	case "stream":
		msgs, xerr := client.XRange(ctx, key, "-", "+").Result()
		if xerr != nil {
			err = xerr
			break
		}
		kv.Stream = make([]StreamEntry, 0, len(msgs))
		for _, m := range msgs {
			fields := make(map[string]string, len(m.Values))
			for k, v := range m.Values {
				fields[k], _ = v.(string)
			}
			kv.Stream = append(kv.Stream, StreamEntry{ID: m.ID, Fields: fields})
		}
		kv.Len = int64(len(kv.Stream))
	}
	if err != nil && err != goredis.Nil {
		return KeyValue{}, err
	}
	return kv, nil
}

// ttlSeconds converts a go-redis TTL/PTTL reply to plain seconds. Negative
// replies mean "no expiry" (-1); go-redis encodes them as tiny durations
// (-1ns), so a naive division would yield 0. Missing keys never reach this
// path (they are reported via Type "none").
func ttlSeconds(d time.Duration) int64 {
	if d < 0 {
		return -1
	}
	return int64(d / time.Second)
}

// applyTTL sets or clears the expiry inside an already-populated pipeline.
func applyTTL(ctx context.Context, pipe goredis.Pipeliner, key string, ttlSeconds int64) error {
	if ttlSeconds > 0 {
		return pipe.Expire(ctx, key, time.Duration(ttlSeconds)*time.Second).Err()
	}
	if ttlSeconds <= 0 {
		return pipe.Persist(ctx, key).Err()
	}
	return nil
}

// SetString creates or overwrites a string key.
func (s *Service) SetString(connName, key, value string, ttlSeconds int64) error {
	client, err := s.client(connName)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	pipe := client.Pipeline()
	pipe.Set(context.Background(), key, value, 0)
	if err := applyTTL(context.Background(), pipe, key, ttlSeconds); err != nil {
		return err
	}
	_, err = pipe.Exec(context.Background())
	return err
}

// writeCmds describes one whole-key rewrite (delete, write, expire).
func writeCmds(ctx context.Context, pipe goredis.Pipeliner, key string) {
	pipe.Del(ctx, key)
}

// SetHash creates or overwrites a hash key from the given fields.
func (s *Service) SetHash(connName, key string, fields map[string]string, ttlSeconds int64) error {
	client, err := s.client(connName)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	ctx := context.Background()
	pipe := client.Pipeline()
	writeCmds(ctx, pipe, key)
	pipe.HSet(ctx, key, fields)
	if err := applyTTL(ctx, pipe, key, ttlSeconds); err != nil {
		return err
	}
	_, err = pipe.Exec(ctx)
	return err
}

// HashSetField sets one hash field without touching the others.
func (s *Service) HashSetField(connName, key, field, value string) error {
	client, err := s.client(connName)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	return client.HSet(context.Background(), key, field, value).Err()
}

// HashDelFields removes hash fields.
func (s *Service) HashDelFields(connName, key string, fields []string) error {
	client, err := s.client(connName)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	return client.HDel(context.Background(), key, fields...).Err()
}

// SetList creates or overwrites a list key (values are RPUSHed in order).
func (s *Service) SetList(connName, key string, values []string, ttlSeconds int64) error {
	client, err := s.client(connName)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	ctx := context.Background()
	pipe := client.Pipeline()
	writeCmds(ctx, pipe, key)
	pipe.RPush(ctx, key, values)
	if err := applyTTL(ctx, pipe, key, ttlSeconds); err != nil {
		return err
	}
	_, err = pipe.Exec(ctx)
	return err
}

// SetSet creates or overwrites a set key.
func (s *Service) SetSet(connName, key string, members []string, ttlSeconds int64) error {
	client, err := s.client(connName)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	ctx := context.Background()
	pipe := client.Pipeline()
	writeCmds(ctx, pipe, key)
	pipe.SAdd(ctx, key, members)
	if err := applyTTL(ctx, pipe, key, ttlSeconds); err != nil {
		return err
	}
	_, err = pipe.Exec(ctx)
	return err
}

// SetZSet creates or overwrites a sorted-set key.
func (s *Service) SetZSet(connName, key string, items []ZItem, ttlSeconds int64) error {
	client, err := s.client(connName)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	ctx := context.Background()
	members := make([]goredis.Z, 0, len(items))
	for _, it := range items {
		members = append(members, goredis.Z{Score: it.Score, Member: it.Member})
	}
	pipe := client.Pipeline()
	writeCmds(ctx, pipe, key)
	pipe.ZAdd(ctx, key, members...)
	if err := applyTTL(ctx, pipe, key, ttlSeconds); err != nil {
		return err
	}
	_, err = pipe.Exec(ctx)
	return err
}

// SetStream appends entries to a stream key. When replace is true the key is
// deleted first; otherwise entries are appended to the existing stream.
func (s *Service) SetStream(connName, key string, entries []StreamEntry, ttlSeconds int64, replace bool) error {
	client, err := s.client(connName)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	ctx := context.Background()
	pipe := client.Pipeline()
	if replace {
		writeCmds(ctx, pipe, key)
	}
	for _, e := range entries {
		values := make([]any, 0, len(e.Fields)*2)
		for k, v := range e.Fields {
			values = append(values, k, v)
		}
		pipe.XAdd(ctx, &goredis.XAddArgs{Stream: key, Values: values})
	}
	if err := applyTTL(ctx, pipe, key, ttlSeconds); err != nil {
		return err
	}
	_, err = pipe.Exec(ctx)
	return err
}

// DeleteKeys removes keys one by one (cross-slot safe in cluster mode) and
// returns how many were deleted.
func (s *Service) DeleteKeys(connName string, keys []string) (int64, error) {
	client, err := s.client(connName)
	if err != nil {
		return 0, err
	}
	defer func() { _ = client.Close() }()
	ctx := context.Background()
	var deleted int64
	for _, k := range keys {
		n, err := client.Del(ctx, k).Result()
		if err != nil {
			return deleted, err
		}
		deleted += n
	}
	return deleted, nil
}

// RenameKey renames a key; cluster mode rejects cross-slot renames.
func (s *Service) RenameKey(connName, key, newKey string) error {
	client, err := s.client(connName)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	return client.Rename(context.Background(), key, newKey).Err()
}

// SetTTL sets a key's expiry in seconds; ttlSeconds <= 0 removes the expiry.
func (s *Service) SetTTL(connName, key string, ttlSeconds int64) error {
	client, err := s.client(connName)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	ctx := context.Background()
	if ttlSeconds > 0 {
		return client.Expire(ctx, key, time.Duration(ttlSeconds)*time.Second).Err()
	}
	return client.Persist(ctx, key).Err()
}

// ---- helpers ----

// infoField extracts one field from a Redis INFO document.
func infoField(info, field string) string {
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if k, v, ok := strings.Cut(line, ":"); ok && k == field {
			return v
		}
	}
	return ""
}

// clusterNodes lists the node addresses of a cluster client via CLUSTER
// SHARDS; falls back to the configured addresses when discovery fails.
func clusterNodes(ctx context.Context, client goredis.UniversalClient) []string {
	cc, ok := client.(*goredis.ClusterClient)
	if !ok {
		return nil
	}
	shards, err := cc.ClusterShards(ctx).Result()
	if err == nil {
		seen := map[string]bool{}
		var nodes []string
		for _, shard := range shards {
			for _, n := range shard.Nodes {
				addr := n.Endpoint
				if addr == "" {
					addr = fmt.Sprintf("%s:%d", n.IP, n.Port)
				}
				if addr != ":" && !seen[addr] {
					seen[addr] = true
					nodes = append(nodes, addr)
				}
			}
		}
		if len(nodes) > 0 {
			sort.Strings(nodes)
			return nodes
		}
	}
	return append([]string{}, cc.Options().Addrs...)
}

func parseCursor(cursor string) uint64 {
	n, err := strconv.ParseUint(cursor, 10, 64)
	if err != nil {
		return 0
	}
	return n
}
