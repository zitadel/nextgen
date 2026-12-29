import { mkdtemp, realpath, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { AppError, appEnvironment, freePort, startApp } from "../../../src/app/server";
import type { CheckTarget } from "../../../src/login";

const targetOn = (port: number): CheckTarget => ({
  baseUrl: "http://localhost:8080",
  projectId: "prj_1",
  projectSecret: "sk_secret",
  publishableKey: "pk_public",
  origin: `http://localhost:${port}`,
});

describe("appEnvironment", () => {
  const env = appEnvironment(targetOn(4321));

  it("tells the app where to listen and which project to use", () => {
    expect(env).toMatchObject({
      PORT: "4321",
      ZITADEL_ISSUER: "http://localhost:4321",
      ZITADEL_URL: "http://localhost:8080",
      ZITADEL_PROJECT_ID: "prj_1",
      NEXT_PUBLIC_ZITADEL_PROJECT_ID: "prj_1",
      VITE_ZITADEL_PUBLISHABLE_KEY: "pk_public",
    });
  });

  it("gives the secret no name a framework hands to the browser", () => {
    const names = Object.keys(env).filter((name) => env[name] === "sk_secret");
    expect(names).toEqual(["ZITADEL_PROJECT_SECRET"]);
  });
});

describe("startApp", () => {
  let dir: string;

  beforeEach(async () => {
    dir = await realpath(await mkdtemp(join(tmpdir(), "checks-server-")));
  });

  afterEach(async () => {
    await rm(dir, { recursive: true, force: true });
  });

  const answers = (origin: string) =>
    fetch(origin).then(
      (response) => response.text(),
      () => undefined,
    );

  it("runs the command in the project's folder, and stops everything it started", async () => {
    await writeFile(
      join(dir, "app.mjs"),
      `import { createServer } from "node:http";
      createServer((_, response) => {
        console.log("asked");
        response.end([process.cwd(), process.env.ZITADEL_PROJECT_ID].join(" "));
      }).listen(process.env.PORT);`,
    );
    const target = targetOn(await freePort());

    // Behind another command, as a package manager's script is.
    const app = await startApp("echo building && node app.mjs", dir, target);
    // The request that found the app up is printed too, and may arrive after the answer.
    await expect.poll(() => app.output()).toContain("asked");
    const before = app.printed();
    const said = await answers(target.origin);

    expect(said).toBe(`${dir} prj_1`);
    await expect.poll(() => app.output(before)).toBe("asked");
    expect(app.output()).toContain("building");

    await app.stop();
    await expect(answers(target.origin)).resolves.toBeUndefined();
  });

  it.skipIf(process.platform === "win32")(
    "stops what a command started, also what goes on after the command itself has gone",
    async () => {
      // It takes no notice of being told to stop, and holds the command's output open.
      await writeFile(
        join(dir, "app.mjs"),
        `import { createServer } from "node:http";
        process.on("SIGTERM", () => {});
        createServer((_, response) => response.end("up")).listen(process.env.PORT);`,
      );
      const target = targetOn(await freePort());
      const app = await startApp("node app.mjs & wait", dir, target);
      expect(await answers(target.origin)).toBe("up");

      await app.stop();

      await expect(answers(target.origin)).resolves.toBeUndefined();
    },
    15_000,
  );

  it.skipIf(process.platform !== "linux")(
    "does not wait for what has ended and nothing collected",
    async () => {
      await writeFile(
        join(dir, "app.mjs"),
        `import { createServer } from "node:http";
        createServer((_, response) => response.end("up")).listen(process.env.PORT);`,
      );
      const target = targetOn(await freePort());
      // What the app was started by has left for a group of its own, and never asks how it went.
      const app = await startApp(
        "(node app.mjs & exec setsid sleep 8 >/dev/null 2>&1) & wait",
        dir,
        target,
      );
      expect(await answers(target.origin)).toBe("up");

      const told = Date.now();
      await app.stop();

      expect(Date.now() - told).toBeLessThan(3_000);
      await expect(answers(target.origin)).resolves.toBeUndefined();
    },
    15_000,
  );

  it("says what an app that does not come up printed about it", async () => {
    const command = `node -e 'console.log("starting"); console.error("Error: no database"); console.log("bye"); process.exit(3)'`;
    const target = targetOn(await freePort());

    const failure = await startApp(command, dir, target).catch((error: unknown) => error);

    expect(failure).toBeInstanceOf(AppError);
    expect(failure).toMatchObject({
      kind: "start",
      message: `the app did not start: it exited (3) before it answered on ${target.origin}. It printed: Error: no database`,
    });
    expect((failure as AppError).output).toContain("bye");
  });

  it("starts nothing for a run that was cancelled", async () => {
    const signal = AbortSignal.abort(new Error("cancelled"));
    await expect(startApp("node app.mjs", dir, { ...targetOn(1), signal })).rejects.toThrow(
      "cancelled",
    );
  });
});
