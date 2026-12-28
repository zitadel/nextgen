import { execFileSync } from "node:child_process";
import { mkdirSync, readFileSync } from "node:fs";
import https from "node:https";
import { join } from "node:path";

/**
 * The host of the lane's OAuth clients, which no server knows beforehand:
 * `/clients/<name>.json` is the client ID metadata document of the client
 * `<name>` (ADR 082 §9), and `/callback` the page each returns to. A client's
 * document must be on https, so the host mints a certificate with `openssl`
 * into `dir` for the run, and no private key is checked in. The server under
 * test trusts it through SSL_CERT_FILE (`../playwright.config.mts`).
 *
 * Usage: node client-documents.mjs <port> <dir>
 */
const [port, dir] = process.argv.slice(2);
const origin = `https://127.0.0.1:${port}`;
const certPath = join(dir, "cert.pem");
const keyPath = join(dir, "key.pem");

mkdirSync(dir, { recursive: true });
execFileSync(
  "openssl",
  [
    ...["req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes"],
    ...["-days", "1", "-subj", "/CN=OAuth client documents"],
    ...["-addext", "subjectAltName=IP:127.0.0.1", "-keyout", keyPath, "-out", certPath],
  ],
  { stdio: "ignore" },
);

https
  .createServer({ cert: readFileSync(certPath), key: readFileSync(keyPath) }, (req, res) => {
    const { pathname } = new URL(req.url ?? "/", origin);
    const name = /^\/clients\/([a-z-]+)\.json$/.exec(pathname)?.[1];
    if (name) {
      res.writeHead(200, { "content-type": "application/json" }).end(
        JSON.stringify({
          client_id: `${origin}${pathname}`,
          client_name: name,
          redirect_uris: [`${origin}/callback`],
          grant_types: ["authorization_code", "refresh_token"],
          response_types: ["code"],
          token_endpoint_auth_method: "none",
        }),
      );
      return;
    }
    res.writeHead(pathname === "/callback" ? 200 : 404, { "content-type": "text/plain" }).end();
  })
  .listen(Number(port), "127.0.0.1");
