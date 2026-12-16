---
applyTo: "deploy/cloud/**,.github/workflows/cloud-*.yml,.github/workflows/infra.yml,.github/actions/cloud-images/**"
---

# Cloud Deploy Review Instructions

The rules are in [`deploy/cloud/AGENTS.md`](../../deploy/cloud/AGENTS.md).
Merging a change here deploys it, so review it as a production change.
Review heuristics on top:

- Flag a new or wider Google role, and a federation binding in `github.tf`
  that does not require one workflow on `main`.
- Flag an IP address, a customer name or a secret value: the repository is
  public.
