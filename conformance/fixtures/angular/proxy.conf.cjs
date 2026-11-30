// zitadel-cli: managed-file v1
const { existsSync, readFileSync } = require("node:fs");
const { join } = require("node:path");
const { parseEnv } = require("node:util");
const env = { ...process.env };
for (const file of [".env.development.local", ".env.development", ".env.local", ".env"]) {
  if (existsSync(file)) {
    for (const [key, value] of Object.entries(parseEnv(readFileSync(file, "utf8")))) {
      if (env[key] === undefined) {
        env[key] = value;
      }
    }
  }
}
function loadZitadel() {
  try {
    return require("./zitadel.js");
  } catch (error) {
    throw new Error("zitadel.js could not be loaded: " + error.message + '. It is an ES module, so package.json must not set "type": "commonjs".');
  }
}
// The developer's own entries, in proxy.conf.local.cjs beside this file, which no setup rewrites.
const localProxy = join(__dirname, "proxy.conf.local.cjs");
const ownEntries = existsSync(localProxy) ? require(localProxy) : {};
module.exports = { ...loadZitadel().zitadelProxy(env, "http://localhost:8318"), ...ownEntries };
