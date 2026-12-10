---
"@zitadel/server": minor
"@zitadel/api": minor
---

A project sends its mail through its own provider: `email` in the login config names Resend (an API key) or an SMTP server, its secrets as `${{ NAME }}` references to secret variables, read when each message goes out over the hardened egress path. An unclaimed project, and a claimed one without `email`, sends nothing: its mail lands in the dev inbox, which `GET /dev_inbox/messages` (`listDevMessages`, scope `dev_inbox.read`) reads for 24 hours. `createInvitation` takes the invitee's `email` and mails the link, answering `email_delivery`. Each message emits `email.sent` or `email.failed`, without the address, code or link.
