import { checkTraceRole } from "./wasm/hyperdrive.mjs";
import { launcher, need, preview, pscale, run } from "./lifecycle.mjs";

function connection(value, port) {
  // URL's constructor includes the input in its error. A freshly minted
  // role password is not one of the secrets known to GitHub's log filter.
  const url = URL.parse(value);
  if (
    !url ||
    !["postgres:", "postgresql:"].includes(url.protocol) ||
    !url.hostname.endsWith(".psdb.cloud") ||
    url.port !== String(port) ||
    !url.username ||
    !url.password
  )
    throw new Error("Unexpected PlanetScale endpoint");
  url.search = "sslmode=verify-full&sslrootcert=system";
  return url;
}

export function previewMigrator(value = need("CLOUD_PREVIEW_MIGRATOR_DATABASE_URL")) {
  const url = connection(value, 5432);
  if (url.pathname !== "/postgres") throw new Error("Expected the preview cluster base database");
  return url;
}

function sql(url, db, input) {
  return run("psql", ["-XqAt", "-v", "ON_ERROR_STOP=1"], {
    quiet: true,
    input,
    env: {
      PGDATABASE: db,
      PGHOST: url.hostname,
      PGPORT: "5432",
      PGUSER: decodeURIComponent(url.username),
      PGPASSWORD: decodeURIComponent(url.password),
      PGSSLMODE: "verify-full",
      PGSSLROOTCERT: "/etc/ssl/certs/ca-certificates.crt",
      PGCONNECT_TIMEOUT: "10",
    },
  }).stdout.trim();
}

export function checkName(binary, pr, migrator) {
  // Let the launcher apply its current preview schema epoch and hash.
  const result = run(binary, ["drop-preview", "--dry-run", "--", preview(pr).ref], {
    quiet: true,
    env: { CLOUD_MIGRATOR_DATABASE_URL: migrator.href },
  });
  const db = /^launcher: would drop preview database (preview_cf_pr_\d+_[a-f0-9]{8})$/m.exec(
    result.stderr,
  )?.[1];
  if (!db?.startsWith(`preview_cf_pr_${pr}_`)) throw new Error("Unexpected preview database");
  return db;
}

function grant(migrator, app, db) {
  const role = sql(
    app,
    db,
    `SELECT current_user WHERE NOT (
    pg_has_role(current_user,'postgres','MEMBER') OR
    pg_has_role(current_user,'pg_read_all_data','MEMBER') OR
    pg_has_role(current_user,'pg_write_all_data','MEMBER') OR
    has_schema_privilege(current_user,'zitadel_nextgen','CREATE'))`,
  );
  grantRole(migrator, db, role);
}
function grantRole(migrator, db, role) {
  if (!/^[a-zA-Z0-9_.-]+$/.test(role) || role.toLowerCase() === "public")
    throw new Error("Unsafe application role");
  sql(
    migrator,
    db,
    `BEGIN;
    GRANT CONNECT ON DATABASE "${db}" TO "${role}";
    GRANT USAGE ON SCHEMA zitadel_nextgen TO "${role}";
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA zitadel_nextgen TO "${role}";
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA zitadel_nextgen TO "${role}";
    REVOKE ALL ON TABLE zitadel_nextgen.goose_db_version FROM "${role}";
    COMMIT;`,
  );
}

export function prepare(release, keys, dataDir) {
  const ephemeral = release.target === "preview";
  const migrator = ephemeral
    ? previewMigrator()
    : connection(need("CF_MIGRATOR_DATABASE_URL"), 5432);
  const pooled = ephemeral ? new URL(migrator) : connection(need("CF_DATABASE_URL"), 6432);
  pooled.port = "6432";
  if (pooled.hostname !== migrator.hostname || pooled.pathname !== migrator.pathname)
    throw new Error("Mismatched database pair");
  const branch = release.launcher.VERCEL_GIT_COMMIT_REF;
  const admin = need("CF_BOOTSTRAP_ADMIN_USER_JSON_B64");
  if (JSON.parse(Buffer.from(admin, "base64").toString()).header?.id !== "user_platformadmin") {
    throw new Error("Unexpected bootstrap user ID");
  }
  const env = {
    ...release.launcher,
    ...keys,
    CLOUD_MIGRATOR_DATABASE_URL: migrator.href,
    CLOUD_DATABASE_URL: pooled.href,
    NEXTGEN_SERVER_DATA_DIR: dataDir,
    BOOTSTRAP_ADMIN_USER_JSON_B64: admin,
    CLOUD_PRODUCTION_BRANCH: release.target === "production" ? branch : "main",
  };
  if (ephemeral) {
    const pr = need("PR");
    if (branch !== preview(pr).ref || release.name !== preview(pr).name)
      throw new Error("Mismatched PR");
    const db = checkName(launcher, pr, migrator);
    if (release.benchmarkHash && db !== "preview_cf_pr_4022_454ae7bf")
      throw new Error("Hyperdrive preview database has changed");
    const name = `${preview(pr).rolePrefix + need("GITHUB_RUN_ID")}_${need("GITHUB_RUN_ATTEMPT")}`;
    // Leave the old credential valid while the old Worker drains. Even an
    // interrupted deployment leaves only a short-lived, non-admin role.
    const role = pscale("create", name, "--ttl", "73h");
    const app = connection(role.database_url, 5432);
    if (
      role.name !== name ||
      role.status !== "active" ||
      role.with_replication ||
      app.hostname !== migrator.hostname ||
      app.pathname !== "/postgres" ||
      !(Date.parse(role.expires_at) >= release.expires)
    )
      throw new Error("Unexpected preview role");
    console.log("Migrating and seeding", db);
    run(launcher, ["migrate"], { quiet: true, env });
    run(launcher, ["seed"], { quiet: true, env });
    grant(migrator, app, db);
    if (release.experiment) {
      const cfg = release.experiment;
      const rows = pscale("list", "--name", cfg.role, "--per-page", "100");
      const role = checkTraceRole(release, rows, migrator.hostname, db);
      const checked = sql(
        migrator,
        db,
        `SELECT rolname FROM pg_roles WHERE rolname='${role}'
        AND NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls OR
        pg_has_role(rolname,'postgres','MEMBER') OR pg_has_role(rolname,'pg_read_all_data','MEMBER')
        OR pg_has_role(rolname,'pg_write_all_data','MEMBER') OR has_schema_privilege(rolname,'zitadel_nextgen','CREATE'))`,
      );
      if (checked !== role) throw Error("Expected a restricted temporary role");
      grantRole(migrator, db, checked);
    }
    app.port = "6432";
    return app.href;
  }
  if (migrator.username === pooled.username)
    throw new Error("Use separate stable runtime and migration roles");
  console.log("Migrating and seeding", release.target);
  run(launcher, ["migrate"], { quiet: true, env });
  run(launcher, ["seed"], { quiet: true, env });
  return pooled.href;
}
