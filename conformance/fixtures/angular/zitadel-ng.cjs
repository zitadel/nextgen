// zitadel-cli: managed-file v1
// Writes the project id and the publishable key into src/app/zitadel-project.ts, which .gitignore
// excludes, then runs the Angular CLI with the arguments it was given. Both come from the
// environment, else from .env.local, which zitadel project create writes.
const { readFileSync, writeFileSync } = require("node:fs");
const { join } = require("node:path");
const util = require("node:util");

// The text of file, or undefined when there is none to read: one read, so
// nothing can change the file between a check and its use.
function read(file) {
  try {
    return readFileSync(file, "utf8");
  } catch {
    return undefined;
  }
}

function fromEnvLocal(name) {
  const text = read(join(__dirname, ".env.local"));
  if (text === undefined) return undefined;
  if (typeof util.parseEnv !== "function") {
    throw new Error("Reading .env.local needs Node.js 20.12 or newer; or set the variable in the environment.");
  }
  return util.parseEnv(text)[name];
}

const projectId = process.env.ZITADEL_PROJECT_ID || fromEnvLocal("ZITADEL_PROJECT_ID");
if (!projectId) {
  throw new Error("ZITADEL_PROJECT_ID is not set: add it to .env.local (zitadel project create writes it) or to the environment.");
}
const publishableKey = process.env.ZITADEL_PUBLISHABLE_KEY || fromEnvLocal("ZITADEL_PUBLISHABLE_KEY");
if (!publishableKey) {
  throw new Error("ZITADEL_PUBLISHABLE_KEY is not set: add it to .env.local (zitadel project create writes it) or to the environment.");
}
const path = join(__dirname, "src/app/zitadel-project.ts");
const contents = `// Written by zitadel-ng.cjs from ZITADEL_PROJECT_ID and ZITADEL_PUBLISHABLE_KEY. Not committed.\nexport const ZITADEL_PROJECT_ID = ${JSON.stringify(projectId)};\nexport const ZITADEL_PUBLISHABLE_KEY = ${JSON.stringify(publishableKey)};\n`;
if (read(path) !== contents) {
  writeFileSync(path, contents);
}
require("@angular/cli/bin/ng.js");
