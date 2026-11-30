// zitadel-cli: managed-file v1
const { existsSync } = require("node:fs");
for (const file of [".env.development.local", ".env.development", ".env.local", ".env"]) {
  if (existsSync(file)) {
    process.loadEnvFile(file);
  }
}
function loadZitadel() {
  try {
    return require("./zitadel.js");
  } catch (error) {
    throw new Error("zitadel.js could not be loaded: " + error.message + '. It is an ES module, so package.json must not set "type": "commonjs".');
  }
}
module.exports = loadZitadel().zitadelProxy(process.env, "http://localhost:8318");
