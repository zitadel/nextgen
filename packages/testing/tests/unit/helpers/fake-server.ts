import { chmod, mkdtemp, readFile, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

export interface FakeServerBehavior {
  /** Exit as the real server does on a taken port, the first N starts. */
  portInUseBeforeSuccess?: number;
  /** Exit with this code before listening, every start. */
  exitCode?: number;
  /** Ignore SIGTERM, so only a SIGKILL ends it. */
  ignoreTerm?: boolean;
  /** Wait this long before the bind, as the real server's migrations do. */
  delayMs?: number;
}

export interface FakeServer {
  binPath: string;
  /** The NEXTGEN_* environment of every start, and its PID, in order. */
  starts(): Promise<Record<string, string>[]>;
}

/**
 * Generates a stand-in for the server binary: records its environment, then
 * listens where NEXTGEN_SERVER_ADDRESS says and answers `/readyz` until it is
 * signalled.
 */
export async function fakeServerBin(behavior: FakeServerBehavior = {}): Promise<FakeServer> {
  const dir = await mkdtemp(join(tmpdir(), "zitadel-testing-fake-server-"));
  const recordPath = join(dir, "starts.jsonl");
  const binPath = join(dir, "fake-server.cjs");
  const script = `#!/usr/bin/env node
const fs = require("node:fs");
const http = require("node:http");
const env = Object.fromEntries(Object.entries(process.env).filter(([k]) => k.startsWith("NEXTGEN_")));
env.PID = String(process.pid);
fs.appendFileSync(${JSON.stringify(recordPath)}, JSON.stringify(env) + "\\n");
const starts = fs.readFileSync(${JSON.stringify(recordPath)}, "utf8").trim().split("\\n").length;
setTimeout(() => {
  if (${JSON.stringify(behavior.exitCode ?? null)} !== null) {
    console.error("boom: migration failed");
    process.exit(${JSON.stringify(behavior.exitCode ?? 0)});
  }
  // The real server logs this line, then binds.
  console.error('level=INFO msg="server listening for requests" address=' + env.NEXTGEN_SERVER_ADDRESS);
  if (starts <= ${JSON.stringify(behavior.portInUseBeforeSuccess ?? 0)}) {
    console.error("listen tcp " + env.NEXTGEN_SERVER_ADDRESS + ": bind: address already in use");
    process.exit(1);
  }
  if (${JSON.stringify(behavior.ignoreTerm ?? false)}) process.on("SIGTERM", () => {});
  const [host, port] = env.NEXTGEN_SERVER_ADDRESS.split(":");
  http.createServer((req, res) => { res.statusCode = req.url === "/readyz" ? 200 : 404; res.end(); }).listen(Number(port), host);
}, ${JSON.stringify(behavior.delayMs ?? 0)});
`;
  await writeFile(binPath, script);
  await chmod(binPath, 0o755);
  return {
    binPath,
    async starts() {
      const text = await readFile(recordPath, "utf8").catch(() => "");
      return text
        .trim()
        .split("\n")
        .filter(Boolean)
        .map((line) => JSON.parse(line) as Record<string, string>);
    },
  };
}
