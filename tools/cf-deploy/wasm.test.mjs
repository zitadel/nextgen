import assert from "node:assert/strict";
import test from "node:test";
import { LoginRuntime } from "./wasm/runtime.mjs";

test("Go bootstrap sees only its own host, even when boots overlap", async () => {
  const warm = new LoginRuntime(true);
  const plain = new LoginRuntime(false);
  const first = Promise.withResolvers();
  const other = Promise.withResolvers();
  let warmKey;
  const start = warm.start(async (key) => {
    warmKey = key;
    first.resolve();
    await other.promise;
    return globalThis.ngHosts.get(key);
  });
  await first.promise;
  await plain.start(async (key) => {
    assert.notEqual(key, warmKey);
    return globalThis.ngHosts.get(key);
  });
  other.resolve();
  await start;
  assert.equal(warm.instance, warm.host);
  assert.equal(plain.instance, plain.host);
  assert.equal(warm.instance.warm, true);
  assert.equal(plain.instance.warm, false);
  assert.equal(globalThis.ngHosts.size, 0);
});

test("a failed bootstrap releases its host for a fresh attempt", async () => {
  const runtime = new LoginRuntime(true);
  await assert.rejects(
    runtime.start(async () => {
      throw Error("boot");
    }),
    /boot/,
  );
  assert.equal(globalThis.ngHosts.size, 0);
  assert.equal(runtime.instance, undefined);
  await runtime.start(async () => "ready");
  assert.equal(runtime.instance, "ready");
});

test("serialize within an object and release on failure without blocking other objects", async () => {
  const first = new LoginRuntime(true);
  const second = new LoginRuntime(true);
  const active = Promise.withResolvers();
  const done = Promise.withResolvers();
  const order = [];
  const failed = first.run(async () => {
    order.push("start");
    active.resolve();
    await done.promise;
    order.push("cleanup");
    throw Error("closed");
  });
  await active.promise;
  const next = first.run(async () => order.push("next"));
  await second.run(async () => order.push("independent"));
  assert.deepEqual(order, ["start", "independent"]);
  done.resolve();
  await assert.rejects(failed, /closed/);
  await next;
  assert.deepEqual(order, ["start", "independent", "cleanup", "next"]);
});
