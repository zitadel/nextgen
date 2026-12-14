import { readFileSync } from "node:fs";
import { gunzipSync } from "node:zlib";
import assert from "node:assert/strict";
import { pathToFileURL } from "node:url";

const [originalPath, file] = process.argv.slice(2);
await import(pathToFileURL(file + "/wasm_exec.js"));
const go = new globalThis.Go();
const instantiate = (path) =>
  new WebAssembly.Instance(new WebAssembly.Module(readFileSync(path)), go.importObject);
const original = new Uint8Array(instantiate(originalPath).exports.mem.buffer);
const restored = new Uint8Array(instantiate(file + "/app.wasm").exports.mem.buffer);
restored.set(gunzipSync(readFileSync(file + "/image.bin")));
assert.equal(original.length, restored.length);
assert.equal(Buffer.compare(original, restored), 0);
console.log(original.length, "initial memory bytes identical");
