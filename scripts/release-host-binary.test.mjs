import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtemp, stat } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "vitest";

import { isHostPlatform, writePlaceholderBinary } from "./release.mjs";

test("isHostPlatform maps Node's platform and arch to Go's", () => {
  const linuxArm = { platform: "linux", arch: "arm64" };
  assert.equal(isHostPlatform({ goos: "linux", goarch: "arm64" }, linuxArm), true);
  assert.equal(isHostPlatform({ goos: "linux", goarch: "amd64" }, linuxArm), false);
  assert.equal(isHostPlatform({ goos: "darwin", goarch: "arm64" }, linuxArm), false);
  assert.equal(
    isHostPlatform({ goos: "windows", goarch: "amd64" }, { platform: "win32", arch: "x64" }),
    true,
  );
});

test("a placeholder binary is executable and fails when run", async () => {
  const output = join(await mkdtemp(join(tmpdir(), "placeholder-")), "bin", "nextgen");
  await writePlaceholderBinary(output, { packageName: "@zitadel/server-win32-x64" });
  assert.equal((await stat(output)).mode & 0o111, 0o111);
  if (process.platform !== "win32") {
    const result = spawnSync(output, { encoding: "utf8" });
    assert.equal(result.status, 1);
    assert.match(result.stderr, /placeholder, not built in this run/);
  }
});
