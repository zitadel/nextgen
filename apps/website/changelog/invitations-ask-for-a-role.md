---
title: Every invitation asks for a role, and spots who already has access
summary: Invite member no longer preselects a role, so a link never grants Admin by default, and only a project's admins see it. Someone who already has access sees their role on the invitation page instead of Join and Decline, and the invitation stays pending for the person it was meant for.
date: 2026-11-30T09:58Z
cloud: true
pulls: [3339, 3360, 3403]
---

In Project Settings → **Members**, **Invite member** no longer preselects a role, and **Create invitation** stays disabled until you pick one, so a link no longer grants Admin by default.

- People who are not admins of the project no longer see **Invite member**, and the **Invitations** tab tells them that only admins can see invitations instead of showing an error.
- Someone who already has access to the project, through a grant, a team, the owning team or by operating the deployment, sees their role on the invitation page instead of **Join project** and **Decline invitation**. The invitation stays pending for the person it was meant for.
- The API refuses the same: accepting or declining such an invitation answers `409 inv.already_member` with the caller's role, and `lookupInvitation` returns that role as `membership` beforehand.
- The team that owns the project carries an **Owner** badge on the Members tab ([#3442](https://github.com/zitadel/nextgen/pull/3442)).

[Manage project access](https://preview.zitadel.com/docs/guides/manage-project-access)
