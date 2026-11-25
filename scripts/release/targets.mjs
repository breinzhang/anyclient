// The release target table: one row per build job. `target` names the job,
// the artifact and the release asset suffix. `npm` follows Node's own
// `${process.platform}-${process.arch}` so the launcher resolves packages
// without a lookup table.
import { APP_NAME } from "./common.mjs";

export const TARGETS = [
  { target: "macos-arm64", os: "darwin", arch: "arm64", npmOs: "darwin", npmCpu: "arm64" },
  { target: "macos-x64", os: "darwin", arch: "amd64", npmOs: "darwin", npmCpu: "x64" },
  { target: "linux-x64", os: "linux", arch: "amd64", npmOs: "linux", npmCpu: "x64" },
  { target: "linux-arm64", os: "linux", arch: "arm64", npmOs: "linux", npmCpu: "arm64" },
  { target: "windows-x64", os: "windows", arch: "amd64", npmOs: "win32", npmCpu: "x64" },
  { target: "windows-arm64", os: "windows", arch: "arm64", npmOs: "win32", npmCpu: "arm64" },
];
for (const t of TARGETS) t.npm = `${t.npmOs}-${t.npmCpu}`;

export function findTarget(name) {
  const target = TARGETS.find((t) => t.target === name);
  if (!target) {
    const known = TARGETS.map((t) => t.target).join(", ");
    throw new Error(`unknown target "${name}" (expected one of: ${known})`);
  }
  return target;
}

// Files uploaded to the GitHub Release for a target, all under dist/<target>/.
export function releaseAssets(t, version) {
  const stem = `${APP_NAME}-${version}-${t.target}`;
  switch (t.os) {
    case "darwin":
      return [`${stem}.dmg`, `${stem}.zip`];
    case "windows":
      return [`${stem}-setup.exe`, `${stem}-portable.zip`];
    default:
      return [`${stem}.deb`, `${stem}.rpm`];
  }
}

// The prebuilt program shipped inside the npm platform package: where it is
// read from under dist/<target>/ and where it lands inside the package.
export function payload(t, version) {
  const stem = `${APP_NAME}-${version}-${t.target}`;
  if (t.os === "darwin") return { source: `${stem}.zip`, file: `${APP_NAME}.app.zip` };
  if (t.os === "windows") return { source: `payload/${APP_NAME}.exe`, file: `${APP_NAME}.exe` };
  return { source: "payload/localdevtool", file: "localdevtool" };
}
