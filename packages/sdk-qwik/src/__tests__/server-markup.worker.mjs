import { fileURLToPath } from "node:url";
import { parentPort } from "node:worker_threads";

import { qwikVite } from "@qwik.dev/core/optimizer";
import { createServer } from "vite";

// Compiles the wrapper for the server once, as Qwik Router does, and renders it
// for each request. This runs in a worker because importing Qwik's runtime
// leaves a MessagePort open that would keep Vitest's own process from exiting;
// the parent terminates the worker instead.
const server = await createServer({
  root: fileURLToPath(new URL("../..", import.meta.url)),
  configFile: false,
  logLevel: "silent",
  plugins: [qwikVite({ csr: true })],
  server: { middlewareMode: true, hmr: false, watch: null },
  appType: "custom",
});
let rendered;
try {
  await server.pluginContainer.buildStart({});
  rendered = await server.ssrLoadModule(
    fileURLToPath(new URL("./server-login.tsx", import.meta.url)),
  );
} finally {
  await server.close();
}
parentPort?.on("message", async ({ props, reply }) => {
  try {
    const renders = {
      bind: () => {
        return rendered.renderBind();
      },
      "session-components": () => {
        return rendered.renderSessionComponents();
      },
      login: () => {
        return rendered.renderLogin(props);
      },
    };
    const html = await renders[props.kind ?? "login"]();
    reply.postMessage({ html });
  } catch (error) {
    reply.postMessage({ error });
  }
});
parentPort?.postMessage("loaded");
