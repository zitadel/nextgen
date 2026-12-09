# infra

OpenTofu for the hosted cloud's AWS accounts and Datadog. Layout and the
bootstrap order are in [README.md](README.md); operations are in the
[AWS databases runbook](../docs/runbooks/aws-databases.md).

- Run `tofu fmt -recursive infra` before committing; the `infra` workflow's
  `fmt and validate` job fails otherwise.
- Never put a secret, password, account-specific IP or plan output in a file,
  a PR comment or a log line: this repository and its Actions logs are public.
- Change a module, then both `preview` and `prod` roots pick it up; land it on
  preview first and let the apply run before prod's environment is approved.
- Do not express a switchover, failover or epoch bump as a Tofu change: they
  are operations (runbook), and the modules ignore the writer moving.
- Keep `prevent_destroy` and `deletion_protection` on every cluster; removing
  either needs its own PR that says why.
