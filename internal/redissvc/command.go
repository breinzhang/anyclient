package redissvc

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	goredis "github.com/redis/go-redis/v9"
)

// CommandResult represents one executed Redis command and its formatted output.
type CommandResult struct {
	Command   string `json:"command"`
	Kind      string `json:"kind"`              // status | string | integer | array | map | nil | error
	Output    string `json:"output"`            // redis-cli style readable output
	RawJSON   string `json:"rawJson,omitempty"` // indented JSON for structured or JSON replies
	ElapsedMs int64  `json:"elapsedMs"`
	IsError   bool   `json:"isError"`
	Mutated   bool   `json:"mutated"`
}

var blockedStreamingCommands = map[string]bool{
	"SUBSCRIBE":  true,
	"PSUBSCRIBE": true,
	"SSUBSCRIBE": true,
	"MONITOR":    true,
	"SYNC":       true,
	"PSYNC":      true,
}

var readOnlyCommands = map[string]bool{
	"GET": true, "MGET": true, "GETRANGE": true, "STRLEN": true, "BITCOUNT": true, "BITPOS": true, "GETBIT": true,
	"HGET": true, "HGETALL": true, "HMGET": true, "HKEYS": true, "HVALS": true, "HLEN": true, "HEXISTS": true, "HRANDFIELD": true, "HSCAN": true,
	"LRANGE": true, "LLEN": true, "LINDEX": true, "LPOS": true,
	"SMEMBERS": true, "SCARD": true, "SISMEMBER": true, "SMISMEMBER": true, "SRANDMEMBER": true, "SSCAN": true, "SINTER": true, "SUNION": true, "SDIFF": true,
	"ZRANGE": true, "ZREVRANGE": true, "ZRANGEBYSCORE": true, "ZREVRANGEBYSCORE": true, "ZSCORE": true, "ZMSCORE": true, "ZCARD": true, "ZRANK": true, "ZREVRANK": true, "ZCOUNT": true, "ZSCAN": true,
	"XRANGE": true, "XREVRANGE": true, "XLEN": true, "XINFO": true, "XPENDING": true,
	"TYPE": true, "TTL": true, "PTTL": true, "EXISTS": true, "DBSIZE": true, "KEYS": true, "SCAN": true, "RANDOMKEY": true,
	"INFO": true, "PING": true, "ECHO": true, "TIME": true, "HELLO": true, "LOLWUT": true,
	"CONFIG": true, "CLIENT": true, "CLUSTER": true, "COMMAND": true, "MEMORY": true, "OBJECT": true, "SLOWLOG": true, "LATENCY": true,
	"PFCOUNT": true, "GEOPOS": true, "GEODIST": true, "GEOHASH": true, "GEOSEARCH": true,
}

// ExecCommand parses and runs an arbitrary Redis command on the selected connection.
// Redis server errors (such as WRONGTYPE or unknown command) are returned inside
// CommandResult with IsError=true rather than as a Go error so the console displays them inline.
func (s *Service) ExecCommand(connName, command string) (CommandResult, error) {
	trimmed := strings.TrimSpace(command)
	args, err := parseCommandArgs(trimmed)
	if err != nil {
		return CommandResult{}, err
	}
	cmdUpper := strings.ToUpper(args[0])
	if blockedStreamingCommands[cmdUpper] {
		return CommandResult{}, fmt.Errorf("命令 %s 属于持续阻塞或流式订阅命令，暂不支持在命令台执行", cmdUpper)
	}

	client, err := s.client(connName)
	if err != nil {
		return CommandResult{}, err
	}
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	rawArgs := make([]any, len(args))
	for i, a := range args {
		rawArgs[i] = a
	}

	start := time.Now()
	val, err := client.Do(ctx, rawArgs...).Result()
	elapsed := time.Since(start).Milliseconds()

	if err == goredis.Nil {
		return CommandResult{
			Command:   trimmed,
			Kind:      "nil",
			Output:    "(nil)",
			ElapsedMs: elapsed,
		}, nil
	}
	if err != nil {
		return CommandResult{
			Command:   trimmed,
			Kind:      "error",
			Output:    err.Error(),
			ElapsedMs: elapsed,
			IsError:   true,
		}, nil
	}

	kind, output, rawJSON := formatRedisReply(cmdUpper, val)
	return CommandResult{
		Command:   trimmed,
		Kind:      kind,
		Output:    output,
		RawJSON:   rawJSON,
		ElapsedMs: elapsed,
		Mutated:   isMutatingCommand(cmdUpper, args),
	}, nil
}

func isMutatingCommand(cmdUpper string, args []string) bool {
	if cmdUpper == "CONFIG" && len(args) > 1 && strings.EqualFold(args[1], "SET") {
		return true
	}
	return !readOnlyCommands[cmdUpper]
}

// parseCommandArgs splits a Redis command line supporting double quotes, single quotes,
// escape sequences, and preserved empty quoted arguments ("" / ”).
func parseCommandArgs(input string) ([]string, error) {
	if strings.TrimSpace(input) == "" {
		return nil, fmt.Errorf("请输入 Redis 命令")
	}
	var args []string
	var cur strings.Builder
	inToken := false
	quote := byte(0)

	for i := 0; i < len(input); i++ {
		ch := input[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
				continue
			}
			if ch == '\\' && quote == '"' && i+1 < len(input) {
				i++
				switch input[i] {
				case 'n':
					cur.WriteByte('\n')
				case 'r':
					cur.WriteByte('\r')
				case 't':
					cur.WriteByte('\t')
				case '\\', '"':
					cur.WriteByte(input[i])
				case 'x':
					if i+2 < len(input) {
						if b, err := strconv.ParseUint(input[i+1:i+3], 16, 8); err == nil {
							cur.WriteByte(byte(b))
							i += 2
							continue
						}
					}
					cur.WriteString(`\x`)
				default:
					cur.WriteByte('\\')
					cur.WriteByte(input[i])
				}
				continue
			}
			if ch == '\\' && quote == '\'' && i+1 < len(input) && (input[i+1] == '\'' || input[i+1] == '\\') {
				i++
				cur.WriteByte(input[i])
				continue
			}
			cur.WriteByte(ch)
			continue
		}

		if unicode.IsSpace(rune(ch)) {
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			inToken = true
			continue
		}
		cur.WriteByte(ch)
		inToken = true
	}

	if quote != 0 {
		return nil, fmt.Errorf("命令存在未闭合的引号 %c", quote)
	}
	if inToken {
		args = append(args, cur.String())
	}
	if len(args) == 0 {
		return nil, fmt.Errorf("请输入 Redis 命令")
	}
	return args, nil
}

func formatRedisReply(cmdUpper string, val any) (kind, output, rawJSON string) {
	if val == nil {
		return "nil", "(nil)", ""
	}
	switch v := val.(type) {
	case string:
		normalized := strings.ReplaceAll(v, "\r\n", "\n")
		if isStatusReply(cmdUpper, normalized) {
			return "status", normalized, ""
		}
		return "string", normalized, tryPrettyJSONString(normalized)
	case []byte:
		normalized := strings.ReplaceAll(string(v), "\r\n", "\n")
		if isStatusReply(cmdUpper, normalized) {
			return "status", normalized, ""
		}
		return "string", normalized, tryPrettyJSONString(normalized)
	case int64:
		return "integer", strconv.FormatInt(v, 10), ""
	case uint64:
		return "integer", strconv.FormatUint(v, 10), ""
	case float64:
		return "string", strconv.FormatFloat(v, 'f', -1, 64), ""
	case bool:
		return "status", strconv.FormatBool(v), ""
	case []string:
		items := make([]any, len(v))
		for i, s := range v {
			items[i] = s
		}
		return "array", formatArrayLines(items, ""), marshalPretty(toJSONSafe(items))
	case []any:
		return "array", formatArrayLines(v, ""), marshalPretty(toJSONSafe(v))
	case map[any]any:
		safe := toJSONSafe(v)
		return "map", formatMapLines(v, ""), marshalPretty(safe)
	case map[string]any:
		safe := toJSONSafe(v)
		return "map", formatStringMapLines(v, ""), marshalPretty(safe)
	case map[string]string:
		safe := toJSONSafe(v)
		return "map", formatStrStrMapLines(v, ""), marshalPretty(safe)
	default:
		safe := toJSONSafe(val)
		return "string", fmt.Sprintf("%v", val), marshalPretty(safe)
	}
}

func isStatusReply(cmdUpper, s string) bool {
	if strings.Contains(s, "\n") {
		return false
	}
	if cmdUpper == "PING" && s == "PONG" {
		return true
	}
	return s == "OK" || s == "QUEUED"
}

func tryPrettyJSONString(s string) string {
	t := strings.TrimSpace(s)
	if len(t) < 2 || (t[0] != '{' && t[0] != '[') {
		return ""
	}
	var parsed any
	if err := json.Unmarshal([]byte(t), &parsed); err != nil {
		return ""
	}
	return marshalPretty(parsed)
}

func marshalPretty(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}

// toJSONSafe recursively converts RESP3 map[any]any and byte slices into
// encoding/json-compatible structures.
func toJSONSafe(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		return string(x)
	case string, int, int64, uint64, float64, bool:
		return x
	case []string:
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = toJSONSafe(item)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[fmt.Sprint(k)] = toJSONSafe(val)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = toJSONSafe(val)
		}
		return out
	case map[string]string:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = val
		}
		return out
	default:
		return fmt.Sprint(x)
	}
}

func formatArrayLines(items []any, indent string) string {
	if len(items) == 0 {
		return indent + "(empty array)"
	}
	var b strings.Builder
	width := len(strconv.Itoa(len(items)))
	for i, item := range items {
		if i > 0 {
			b.WriteByte('\n')
		}
		prefix := fmt.Sprintf("%s%*d) ", indent, width, i+1)
		subIndent := indent + strings.Repeat(" ", width+2)
		switch sub := item.(type) {
		case nil:
			b.WriteString(prefix + "(nil)")
		case []any:
			b.WriteString(prefix + "\n" + formatArrayLines(sub, subIndent))
		case map[any]any:
			b.WriteString(prefix + "\n" + formatMapLines(sub, subIndent))
		case map[string]any:
			b.WriteString(prefix + "\n" + formatStringMapLines(sub, subIndent))
		case string:
			b.WriteString(prefix + strconv.Quote(sub))
		case []byte:
			b.WriteString(prefix + strconv.Quote(string(sub)))
		default:
			b.WriteString(prefix + fmt.Sprint(sub))
		}
	}
	return b.String()
}

func formatMapLines(m map[any]any, indent string) string {
	if len(m) == 0 {
		return indent + "(empty map)"
	}
	keys := make([]string, 0, len(m))
	byKey := make(map[string]any, len(m))
	for k, v := range m {
		ks := fmt.Sprint(k)
		keys = append(keys, ks)
		byKey[ks] = v
	}
	sort.Strings(keys)
	return formatSortedKV(keys, byKey, indent)
}

func formatStringMapLines(m map[string]any, indent string) string {
	if len(m) == 0 {
		return indent + "(empty map)"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return formatSortedKV(keys, m, indent)
}

func formatStrStrMapLines(m map[string]string, indent string) string {
	if len(m) == 0 {
		return indent + "(empty map)"
	}
	keys := make([]string, 0, len(m))
	byKey := make(map[string]any, len(m))
	for k, v := range m {
		keys = append(keys, k)
		byKey[k] = v
	}
	sort.Strings(keys)
	return formatSortedKV(keys, byKey, indent)
}

func formatSortedKV(keys []string, m map[string]any, indent string) string {
	var b strings.Builder
	idx := 1
	totalEntries := len(keys) * 2
	width := len(strconv.Itoa(totalEntries))
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%s%*d) %s\n", indent, width, idx, strconv.Quote(k))
		idx++
		val := m[k]
		valPrefix := fmt.Sprintf("%s%*d) ", indent, width, idx)
		subIndent := indent + strings.Repeat(" ", width+2)
		idx++
		switch sub := val.(type) {
		case nil:
			b.WriteString(valPrefix + "(nil)")
		case []any:
			b.WriteString(valPrefix + "\n" + formatArrayLines(sub, subIndent))
		case map[any]any:
			b.WriteString(valPrefix + "\n" + formatMapLines(sub, subIndent))
		case string:
			b.WriteString(valPrefix + strconv.Quote(sub))
		case []byte:
			b.WriteString(valPrefix + strconv.Quote(string(sub)))
		default:
			b.WriteString(valPrefix + fmt.Sprint(sub))
		}
	}
	return b.String()
}
