---
"@zitadel/server": patch
---

An approval (`getApproval`, `approve`, `decline`) carries `asked_by`: the acting client's name and the user it acts for. The approval page shows them, such as "Claude for Ann Lee (ann@shop.example)", instead of the client's URL and the user's ID.
