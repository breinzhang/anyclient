import { reactive, ref } from "vue";
import * as ProfileSvc from "../../bindings/github.com/brein/awstool/internal/profile/service";
import type {
  AWSConn,
  MySQLConn,
  RedisConn,
} from "../../bindings/github.com/brein/awstool/internal/profile/models";

export type ServiceKey = "dynamodb" | "s3" | "redis" | "mysql";

// Per-service connection lists + active selection. Each service keeps its own
// connections (own endpoint), so DynamoDB Local / LocalStack / MinIO / Redis /
// MySQL / AWS Aurora can coexist independently.
export const ddbConns = ref<AWSConn[]>([]);
export const s3Conns = ref<AWSConn[]>([]);
export const redisConns = ref<RedisConn[]>([]);
export const mysqlConns = ref<MySQLConn[]>([]);

export const activeDDBConn = ref<AWSConn | null>(null);
export const activeS3Conn = ref<AWSConn | null>(null);
export const activeRedisConn = ref<RedisConn | null>(null);
export const activeMySQLConn = ref<MySQLConn | null>(null);

export function awsConnMeta(c: AWSConn): string {
  if (c.awsProfile) {
    const profile = `AWS Profile ${c.awsProfile}`;
    return c.region ? `${profile} · ${c.region}` : profile;
  }
  return [c.endpointURL || "AWS", c.region || "us-east-1"].join(" · ");
}

export function mysqlConnMeta(c: MySQLConn): string {
  const port = c.port || 3306;
  const endpoint = `${c.host}:${port}${c.database ? `/${c.database}` : ""}`;
  const tags: string[] = [];
  if (c.isAurora) tags.push("Aurora");
  if (c.authMode === "iam") tags.push("IAM");
  if (c.sshEnabled) tags.push("SSH");
  if (c.readOnly) tags.push("只读");
  return tags.length > 0 ? `${tags.join(" · ")} · ${endpoint}` : endpoint;
}

export async function refreshConns(): Promise<void> {
  const [d, s, r, m] = await Promise.all([
    ProfileSvc.ListDynamoDBConns().catch(() => []),
    ProfileSvc.ListS3Conns().catch(() => []),
    ProfileSvc.ListRedisConns().catch(() => []),
    ProfileSvc.ListMySQLConns().catch(() => []),
  ]);
  ddbConns.value = d ?? [];
  s3Conns.value = s ?? [];
  redisConns.value = r ?? [];
  mysqlConns.value = m ?? [];
  const grab = async <T>(fn: () => Promise<T>): Promise<T | null> => {
    try {
      return await fn();
    } catch {
      return null;
    }
  };
  activeDDBConn.value = await grab(ProfileSvc.GetActiveDynamoDBConn);
  activeS3Conn.value = await grab(ProfileSvc.GetActiveS3Conn);
  activeRedisConn.value = await grab(ProfileSvc.GetActiveRedisConn);
  activeMySQLConn.value = await grab(ProfileSvc.GetActiveMySQLConn);
}

/** Activate a per-service connection and refresh the shared state. */
export async function activateDDBConn(name: string): Promise<void> {
  await ProfileSvc.ActivateDynamoDBConn(name);
  await refreshConns();
}

export async function activateS3Conn(name: string): Promise<void> {
  await ProfileSvc.ActivateS3Conn(name);
  await refreshConns();
}

export async function activateRedisConn(name: string): Promise<void> {
  await ProfileSvc.ActivateRedisConn(name);
  await refreshConns();
}

export async function activateMySQLConn(name: string): Promise<void> {
  await ProfileSvc.ActivateMySQLConn(name);
  await refreshConns();
}

export function activateConn(service: ServiceKey, name: string): Promise<void> {
  if (service === "s3") return activateS3Conn(name);
  if (service === "redis") return activateRedisConn(name);
  if (service === "mysql") return activateMySQLConn(name);
  return activateDDBConn(name);
}

export function errMsg(e: unknown): string {
  if (e == null) return "未知错误";
  if (typeof e === "string") return e;
  // Wails rejects with a RuntimeError whose message is already the full story.
  if (e instanceof Error) return e.name === "RuntimeError" ? e.message : `${e.name}: ${e.message}`;
  // Wails serialises Go errors as strings inside the rejected promise.
  try {
    return JSON.stringify(e);
  } catch {
    return String(e);
  }
}

// The connection manager is one dialog shared by every view; whoever asks for
// it names the service to open on.
export const connModal = reactive<{ open: boolean; service: ServiceKey }>({
  open: false,
  service: "dynamodb",
});

export function openConnModal(service: ServiceKey) {
  connModal.service = service;
  connModal.open = true;
}

const SIDEBAR_OPEN_KEY = "anyclient.sidebar.open";

function loadSidebarOpen(): Record<ServiceKey, boolean> {
  const defaults: Record<ServiceKey, boolean> = { dynamodb: true, s3: true, redis: true, mysql: true };
  try {
    const raw = localStorage.getItem(SIDEBAR_OPEN_KEY);
    if (!raw) return defaults;
    const parsed = JSON.parse(raw) as Partial<Record<ServiceKey, unknown>>;
    return {
      dynamodb: typeof parsed.dynamodb === "boolean" ? parsed.dynamodb : true,
      s3: typeof parsed.s3 === "boolean" ? parsed.s3 : true,
      redis: typeof parsed.redis === "boolean" ? parsed.redis : true,
      mysql: typeof parsed.mysql === "boolean" ? parsed.mysql : true,
    };
  } catch {
    return defaults;
  }
}

export const sidebarOpen = reactive<Record<ServiceKey, boolean>>(loadSidebarOpen());

export function toggleSidebar(service: ServiceKey) {
  sidebarOpen[service] = !sidebarOpen[service];
  try {
    localStorage.setItem(SIDEBAR_OPEN_KEY, JSON.stringify(sidebarOpen));
  } catch {
    // Ignore storage errors in restricted environments.
  }
}
