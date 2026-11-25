import { Events } from "@wailsio/runtime";
import type { ProgressEvent } from "../../bindings/github.com/brein/awstool/internal/s3svc/models";
import type { BatchProgress } from "../../bindings/github.com/brein/awstool/internal/ddb/models";

// Wails wraps emitted payloads; unwrap a single-argument emission.
function unwrap(ev: unknown): unknown {
  const d = (ev as { data?: unknown }).data ?? ev;
  if (Array.isArray(d) && d.length === 1) return d[0];
  return d;
}

export function onS3Progress(
  cb: (p: ProgressEvent) => void
): () => void {
  return Events.On("s3:progress", (ev: unknown) => {
    cb(unwrap(ev) as ProgressEvent);
  });
}

export function onDdbBatch(cb: (p: BatchProgress) => void): () => void {
  return Events.On("ddb:batch", (ev: unknown) => {
    cb(unwrap(ev) as BatchProgress);
  });
}
