import { mkdtemp } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { SignInStore, signInsPath } from "@/lib/sign-in/store";
import { aSignIn } from "@tests/helpers/sign-in";

/**
 * A store in a directory of its own.
 *
 * @returns The store.
 */
async function aStore(): Promise<SignInStore> {
  return new SignInStore(signInsPath(await mkdtemp(join(tmpdir(), "sign-in-store-"))));
}

describe("SignInStore", () => {
  it.each([["http://localhost:9941"], ["http://[::1]:9941"]])(
    "reads a local server's sign-in kept at 127.0.0.1 for %s",
    async (spelling) => {
      const store = await aStore();
      await store.write("http://127.0.0.1:9941", aSignIn({ access_token: "local" }));

      expect((await store.read(spelling))?.access_token).toBe("local");
    },
  );

  it("does not read a local server's sign-in for another port", async () => {
    const store = await aStore();
    await store.write("http://127.0.0.1:9941", aSignIn());

    expect(await store.read("http://localhost:9942")).toBeUndefined();
  });

  it("does not read a local server's sign-in for another loopback address", async () => {
    const store = await aStore();
    await store.write("http://127.0.0.1:9941", aSignIn());

    expect(await store.read("http://127.0.0.2:9941")).toBeUndefined();
  });

  it("keeps a refreshed sign-in under the spelling it was kept at, not beside it", async () => {
    const store = await aStore();
    await store.write("http://127.0.0.1:9941", aSignIn({ access_token: "first" }));

    await store.write("http://localhost:9941", aSignIn({ access_token: "second" }));

    expect([
      (await store.read("http://127.0.0.1:9941"))?.access_token,
      (await store.read("http://localhost:9941"))?.access_token,
    ]).toEqual(["second", "second"]);
  });

  it("forgets a local server's sign-in under any spelling", async () => {
    const store = await aStore();
    await store.write("http://127.0.0.1:9941", aSignIn());

    await store.remove("http://localhost:9941");

    expect(await store.read("http://127.0.0.1:9941")).toBeUndefined();
  });

  it("finds a remote server's sign-in by its exact origin only", async () => {
    const store = await aStore();
    await store.write("https://zitadel.example", aSignIn());

    expect(await store.read("https://zitadel.example:8443")).toBeUndefined();
  });
});
