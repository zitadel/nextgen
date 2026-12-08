---
"@zitadel/server": patch
---

Zitadel Cloud: each region's function reads its own master key (`CLOUD_<CELL>_MASTER_KEY_*`), hop key (`CLOUD_<CELL>_HOP_KEY`) and login to the control plane's writer (`CLOUD_<CELL>_PLATFORM_PRIMARY_DSN`), and falls back to the deployment's shared ones where it has none, so each region's environment can hold only its own secrets. `NEXTGEN_CELL_HOP_KEY` now takes the key in base64, and a function whose hop key does not match its hop secret fails at build time.
