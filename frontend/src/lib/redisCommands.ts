export interface RedisCommandSpec {
  name: string;
  signature: string;
  summary: string;
}

export const REDIS_COMMANDS: ReadonlyArray<RedisCommandSpec> = [
  { name: "PING", signature: "PING [message]", summary: "检测连接是否可用" },
  { name: "ECHO", signature: "ECHO message", summary: "回显指定字符串" },
  { name: "DBSIZE", signature: "DBSIZE", summary: "返回当前数据库 Key 总数" },
  { name: "INFO", signature: "INFO [section ...]", summary: "查看服务器状态与统计信息" },
  { name: "TIME", signature: "TIME", summary: "返回当前服务器时间戳" },
  { name: "SCAN", signature: "SCAN cursor [MATCH pattern] [COUNT count] [TYPE type]", summary: "增量遍历 Key 列表" },
  { name: "KEYS", signature: "KEYS pattern", summary: "按模式查找匹配的 Key" },
  { name: "TYPE", signature: "TYPE key", summary: "查看 Key 的数据类型" },
  { name: "EXISTS", signature: "EXISTS key [key ...]", summary: "检查一个或多个 Key 是否存在" },
  { name: "DEL", signature: "DEL key [key ...]", summary: "删除一个或多个 Key" },
  { name: "UNLINK", signature: "UNLINK key [key ...]", summary: "异步删除一个或多个 Key" },
  { name: "EXPIRE", signature: "EXPIRE key seconds [NX|XX|GT|LT]", summary: "为 Key 设置秒级过期时间" },
  { name: "PEXPIRE", signature: "PEXPIRE key milliseconds", summary: "为 Key 设置毫秒级过期时间" },
  { name: "TTL", signature: "TTL key", summary: "查询 Key 的剩余秒数" },
  { name: "PTTL", signature: "PTTL key", summary: "查询 Key 的剩余毫秒数" },
  { name: "PERSIST", signature: "PERSIST key", summary: "移除 Key 的过期时间" },
  { name: "RENAME", signature: "RENAME key newkey", summary: "重命名 Key" },
  { name: "GET", signature: "GET key", summary: "获取字符串值" },
  { name: "SET", signature: "SET key value [NX|XX] [EX seconds|PX ms]", summary: "设置字符串值" },
  { name: "MGET", signature: "MGET key [key ...]", summary: "批量获取多个字符串值" },
  { name: "MSET", signature: "MSET key value [key value ...]", summary: "批量设置多个键值对" },
  { name: "INCR", signature: "INCR key", summary: "将整数值加 1" },
  { name: "INCRBY", signature: "INCRBY key increment", summary: "将整数值增加指定步长" },
  { name: "DECR", signature: "DECR key", summary: "将整数值减 1" },
  { name: "APPEND", signature: "APPEND key value", summary: "在字符串末尾追加内容" },
  { name: "STRLEN", signature: "STRLEN key", summary: "返回字符串长度" },
  { name: "HGET", signature: "HGET key field", summary: "获取 Hash 指定字段值" },
  { name: "HSET", signature: "HSET key field value [field value ...]", summary: "设置 Hash 一个或多个字段" },
  { name: "HMGET", signature: "HMGET key field [field ...]", summary: "批量获取 Hash 多个字段" },
  { name: "HGETALL", signature: "HGETALL key", summary: "获取 Hash 所有字段和值" },
  { name: "HDEL", signature: "HDEL key field [field ...]", summary: "删除 Hash 指定字段" },
  { name: "HKEYS", signature: "HKEYS key", summary: "获取 Hash 所有字段名" },
  { name: "HLEN", signature: "HLEN key", summary: "获取 Hash 字段数量" },
  { name: "HEXISTS", signature: "HEXISTS key field", summary: "判断 Hash 字段是否存在" },
  { name: "HINCRBY", signature: "HINCRBY key field increment", summary: "为 Hash 整数值字段增量" },
  { name: "LPUSH", signature: "LPUSH key element [element ...]", summary: "从列表头部插入元素" },
  { name: "RPUSH", signature: "RPUSH key element [element ...]", summary: "从列表尾部插入元素" },
  { name: "LPOP", signature: "LPOP key [count]", summary: "从列表头部弹出元素" },
  { name: "RPOP", signature: "RPOP key [count]", summary: "从列表尾部弹出元素" },
  { name: "LRANGE", signature: "LRANGE key start stop", summary: "按区间读取列表元素" },
  { name: "LLEN", signature: "LLEN key", summary: "返回列表长度" },
  { name: "SADD", signature: "SADD key member [member ...]", summary: "向集合添加成员" },
  { name: "SREM", signature: "SREM key member [member ...]", summary: "从集合移除成员" },
  { name: "SMEMBERS", signature: "SMEMBERS key", summary: "获取集合所有成员" },
  { name: "SISMEMBER", signature: "SISMEMBER key member", summary: "判断成员是否属于集合" },
  { name: "SCARD", signature: "SCARD key", summary: "返回集合基数" },
  { name: "ZADD", signature: "ZADD key [NX|XX] [GT|LT] score member [score member ...]", summary: "向有序集合添加成员与分值" },
  { name: "ZREM", signature: "ZREM key member [member ...]", summary: "从有序集合移除成员" },
  { name: "ZRANGE", signature: "ZRANGE key start stop [REV] [WITHSCORES]", summary: "按索引或分值区间读取有序集合" },
  { name: "ZSCORE", signature: "ZSCORE key member", summary: "查询有序集合成员分值" },
  { name: "ZCARD", signature: "ZCARD key", summary: "返回有序集合成员数" },
  { name: "XADD", signature: "XADD key ID field value [field value ...]", summary: "向 Stream 追加消息记录" },
  { name: "XRANGE", signature: "XRANGE key start end [COUNT count]", summary: "按 ID 区间读取 Stream 记录" },
  { name: "XLEN", signature: "XLEN key", summary: "返回 Stream 消息总数" },
  { name: "CONFIG", signature: "CONFIG GET parameter | CONFIG SET parameter value", summary: "读取或修改运行时配置" },
  { name: "CLIENT", signature: "CLIENT LIST | CLIENT INFO", summary: "查看当前连接的客户端信息" },
  { name: "CLUSTER", signature: "CLUSTER INFO | CLUSTER NODES | CLUSTER SHARDS", summary: "查看集群拓扑与状态" },
  { name: "MEMORY", signature: "MEMORY USAGE key | MEMORY STATS", summary: "查看 Key 内存占用与统计" },
  { name: "SLOWLOG", signature: "SLOWLOG GET [count]", summary: "查看慢查询日志" },
  { name: "FLUSHDB", signature: "FLUSHDB [ASYNC|SYNC]", summary: "清空当前数据库所有 Key" },
];

export const QUICK_COMMANDS: ReadonlyArray<{ command: string; description: string }> = [
  { command: "PING", description: "测试延迟" },
  { command: "DBSIZE", description: "统计 Key 数" },
  { command: "INFO server", description: "服务信息" },
  { command: "SCAN 0 COUNT 20", description: "浏览前 20 键" },
];

export function findCommandSpec(input: string): RedisCommandSpec | null {
  const first = input.trimStart().split(/\s+/)[0]?.toUpperCase();
  if (!first) return null;
  return REDIS_COMMANDS.find((c) => c.name === first) ?? null;
}

export function completeCommandPrefix(input: string): string | null {
  const trimmedLeft = input.trimStart();
  if (!trimmedLeft || /\s/.test(trimmedLeft)) return null;
  const upper = trimmedLeft.toUpperCase();
  const matches = REDIS_COMMANDS.filter((c) => c.name.startsWith(upper));
  if (matches.length === 0) return null;
  if (matches.length === 1) return `${matches[0].name} `;
  let common = matches[0].name;
  for (let i = 1; i < matches.length; i++) {
    const name = matches[i].name;
    let j = 0;
    while (j < common.length && j < name.length && common[j] === name[j]) j++;
    common = common.slice(0, j);
  }
  return common.length > upper.length ? common : null;
}
