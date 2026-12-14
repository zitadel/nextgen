import "./wasm_exec.js";
import code from "./app.wasm";
import data from "./image.bin";

export async function restore(env) {
  const go = new globalThis.Go();
  go.env = env;
  globalThis.fs.writeSync = (_fd, bytes) => bytes.length;
  const local = new WebAssembly.Instance(code, go.importObject);
  const bytes = new Uint8Array(data);
  let offset = 0;
  const input = new ReadableStream({
    pull(controller) {
      const part = bytes.subarray(offset, offset + 65536);
      offset += part.length;
      if (part.length) controller.enqueue(part);
      else controller.close();
    },
  });
  const mem = new Uint8Array(local.exports.mem.buffer);
  let written = 0;
  const reader = input.pipeThrough(new DecompressionStream("gzip")).getReader();
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    mem.set(value, written);
    written += value.length;
  }
  return { go, local };
}
