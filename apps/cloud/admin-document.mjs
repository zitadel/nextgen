#!/usr/bin/env node
// Mints the hosted cloud's root account (platform.root_user_id): the credential that goes into the team
// password manager and the bootstrap user document the server imports on its
// first start (BOOTSTRAP_ADMIN_USER_JSON_B64, see ../api/cmd/cloud-launcher/main.go). Called by
// setup-secrets.sh; usable on its own:
//
//   node apps/cloud/admin-document.mjs --email admin@example.com --out DIR
//
// ADMIN_PASSWORD, when set, is the password instead of a random one.
//
// Writes, owner-only and never over an existing file:
//
//   DIR/admin.json       email, password, ids: the password manager's login item
//   DIR/admin-user.json  the document: the password's PBKDF2 hash, never the password
//
// The document uses @zitadel/config/bootstrap-user, as `zitadel start` does,
// including the passlib-style hash the server verifies. It names the platform
// project and the server's default
// user schema, published under schema.builtin_public_base; a document that
// names a schema the server does not have is imported against an empty
// placeholder and its admin could never sign in.
//
// Node only; install the workspace dependencies first. The shared builder
// ships directly, so setup needs no package build.
import { randomBytes } from "node:crypto";
import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { parseArgs } from "node:util";

import { bootstrapUserDocument } from "@zitadel/config/bootstrap-user";

const { values } = parseArgs({
  options: {
    email: { type: "string" },
    out: { type: "string" },
    project: { type: "string", default: "proj_platform" },
    "user-id": { type: "string", default: "user_platformadmin" },
    "schema-url": {
      type: "string",
      default: "https://zitadel.com/schemas/v1/default-human-user.json",
    },
  },
});

if (!values.email || !values.out) {
  console.error(
    "usage: admin-document.mjs --email ADDR --out DIR [--project ID] [--user-id ID] [--schema-url URL]",
  );
  process.exit(64);
}

const admin = {
  email: values.email,
  // A shared test login (the GCP previews' root admin) passes its password
  // in the environment; otherwise every admin gets a password of its own.
  password: process.env.ADMIN_PASSWORD || randomBytes(24).toString("base64url"),
  user_id: values["user-id"],
};

const document = bootstrapUserDocument({
  ...admin,
  project_id: values.project,
  schema_url: values["schema-url"],
});

mkdirSync(values.out, { recursive: true, mode: 0o700 });
// "wx": never over an existing file, whose password a server may already hold.
writeFileSync(join(values.out, "admin.json"), `${JSON.stringify(admin, null, 2)}\n`, {
  mode: 0o600,
  flag: "wx",
});
writeFileSync(join(values.out, "admin-user.json"), `${JSON.stringify(document, null, 2)}\n`, {
  mode: 0o600,
  flag: "wx",
});
console.log(
  `admin ${admin.email} (${admin.user_id}): ${join(values.out, "admin.json")}, document ${join(values.out, "admin-user.json")}`,
);
