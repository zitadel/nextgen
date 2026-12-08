---
"@zitadel/server": patch
---

On a server that offers data residencies (Zitadel Cloud), the console shows where each project's data is kept, by the residency's name ("European Union", "United States"), in the project switcher, in a Residency column on Projects, on the project's Overview and on its Settings. The new-project command asks for the residency and preselects none, since it cannot be changed later. A self-hosted server shows none of this. The console also opens faster: it starts the reads a landing needs together rather than one after another.
