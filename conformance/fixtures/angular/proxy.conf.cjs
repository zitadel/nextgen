// zitadel-cli: managed-file v1
const { readFileSync, existsSync } = require("node:fs");

function loadEnvLocal() {
  if (!existsSync(".env.local")) return {};
  const out = {};
  for (const line of readFileSync(".env.local", "utf8").split(/\r?\n/)) {
    const m = line.match(/^\s*(?:export\s+)?([A-Z_][A-Z0-9_]*)\s*=\s*(.*)$/);
    if (m) {
      const raw = m[2].trim();
      const quoted = raw.match(/^(['"])(.*)\1\s*(?:#.*)?$/);
      out[m[1]] = quoted ? quoted[2] : raw.replace(/\s+#.*$/, "").trim();
    }
  }
  return out;
}

const env = loadEnvLocal();
const server = process.env.ZITADEL_URL ?? env.ZITADEL_URL;
if (!server) {
  throw new Error("ZITADEL_URL is not set; add it to .env.local (zitadel setup writes it).");
}

function stripPrefix(path) {
  return path.replace(/^\/__nextgen/, "").replace(/^(?!\/)/, "/");
}

// The developer's own entries, from proxy.conf.local.cjs when it exists; the managed entry wins.
const localPath = "./proxy.conf.local.cjs";
const local = existsSync(localPath) ? require(localPath) : {};

module.exports = {
  ...local,
  "/__nextgen": {
    target: server,
    changeOrigin: true,
    xfwd: true,
    pathRewrite: stripPrefix,
    rewrite: stripPrefix,
  },
};
