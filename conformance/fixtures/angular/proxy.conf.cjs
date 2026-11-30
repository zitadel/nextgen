// zitadel-cli: managed-file v1
const { existsSync } = require("node:fs");
for (const file of [".env.development.local", ".env.development", ".env.local", ".env"]) {
  if (existsSync(file)) {
    process.loadEnvFile(file);
  }
}
module.exports = require("./zitadel.js").zitadelProxy(process.env, "http://localhost:8318");
