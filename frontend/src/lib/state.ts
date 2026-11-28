import { reactive, ref } from "vue";
import * as ProfileSvc from "../../bindings/github.com/brein/awstool/internal/profile/service";
import type {
  AWSConn,
  RedisConn,
} from "../../bindings/github.com/brein/awstool/internal/profile/models";

export type ServiceKey = "dynamodb" | "s3" | "redis";

// Per-service connection lists + active selection. Each service keeps its own
// connections (own endpoint), so DynamoDB Local / LocalStack / MinIO / Redis
// can coexist independently.
export const ddbConns = ref<AWSConn[]>([]);
export const s3Conns = ref<AWSConn[]>([]);
export const redisConns = ref<RedisConn[]>([]);

export const activeDDBConn = ref<AWSConn | null>(null);
export const activeS3Conn = ref<AWSConn | null>(null);
export const activeRedisConn = ref<RedisConn | null>(null);

export async function refreshConns(): Promise<void> {
  const [d, s, r] = await Promise.all([
    ProfileSvc.ListDynamoDBConns().catch(() => []),
    ProfileSvc.ListS3Conns().catch(() => []),
    ProfileSvc.ListRedisConns().catch(() => []),
  ]);
  ddbConns.value = d ?? [];
  s3Conns.value = s ?? [];
  redisConns.value = r ?? [];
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

export function activateConn(service: ServiceKey, name: string): Promise<void> {
  if (service === "s3") return activateS3Conn(name);
  if (service === "redis") return activateRedisConn(name);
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
