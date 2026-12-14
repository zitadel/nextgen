// One temporary binding, provisioned out of band. No Hyperdrive management
// credentials are required in GitHub. The experiment variable has no secrets.
export function experiment({ id, role, roleId }) {
  if (
    !/^[a-f0-9]{32}$/.test(id) ||
    !/^ng_cf_pr_4022_\d{13}_1$/.test(role) ||
    !/^[a-zA-Z0-9]{12}$/.test(roleId)
  )
    throw Error("Invalid trace experiment");
  return { id, role, roleId };
}
export function checkTraceRole(release, rows, host, db) {
  const cfg = experiment(release.experiment);
  const r = rows.find((x) => x.id === cfg.roleId && x.name === cfg.role);
  if (
    release.target !== "preview" ||
    release.name !== "nextgen-cf-pr-4022" ||
    !release.benchmarkHash ||
    db !== "preview_cf_pr_4022_454ae7bf" ||
    !r ||
    r.status !== "active" ||
    r.with_replication ||
    r.access_host_url !== host ||
    !(Date.parse(r.expires_at) > Date.now()) ||
    !(Date.parse(r.expires_at) - Date.parse(r.created_at) <= 4 * 3600000 + 60000) ||
    !/^[a-zA-Z0-9_-]+\.[a-zA-Z0-9_-]+$/.test(r.username)
  )
    throw Error("Invalid trace role");
  return r.username.split(".")[0];
}
