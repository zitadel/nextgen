# Re-creating a deleted declared application fails on deploy

Found 2026-12-04 while testing the OAuth journey against a local server.

## Repro

1. `z application create --name "Home Portal" --preset web
   --redirect-uri http://localhost:3000/callback`, set the secret, deploy.
   Client `web` gets `client_id` `82e06a8e-...`.
2. `rm .zitadel/applications/home-portal.json`, deploy (5 resources).
3. Run the same `z application create` again: it writes a new
   `client_id` `ad5c248f-...` for the same app and client slug.
4. `z deploy` fails:

   ```
   Error: release: invalid (E_VALIDATION)
   application home-portal: application: a revision may not change a
   client's client_id or remove a client: /clients/0/client_id.
   ```

## Cause

Not a sync issue; the server works as specified.

- Dropping an application from a release keeps the stored application and
  its clients; only the deployments stop serving them.
- The next release that declares slug `home-portal` revises that stored
  application. `changedClientIDIndexes`
  (`apps/api/internal/domain/application.go`) matches clients by slug and
  refuses the changed id with `app.field_immutable`.
- The spec says so on purpose
  (`apps/api/api/openapi/endpoints/releases/build/configuration-bundle.yaml`):
  "A revision may not change a client's `client_id`, even for a client an
  earlier release dropped."
- `application create` mints a fresh `randomUUID()`
  (`apps/cli/src/cli/commands/application/create.ts`) from local files
  only, without asking the server what it stores for that slug.

## Workaround

Put the stored `client_id` back in the application file and deploy. The
secret variable still belongs to that client, so it keeps working. A
different app or client slug also works, but leaves the old one stored.

## Gaps

- CLI: `application create` should look up a stored application and client
  for the slug and reuse its `client_id`, or refuse with a hint.
- Server: the message mentions removing a client though none was removed,
  and does not name the stored `client_id` it expects. Returning it in the
  details would make the fix one step.
- Docs: the CLI hints and `apps/cli/skills/zitadel-cli/SKILL.md` do not say
  that deleting a declared application does not free its slug.
- Console: the variables are hard to find. They sit on the project's
  General tab (`apps/console/src/routes/_authed/project/general.tsx`),
  below Project details and Origins. The application screens, where you
  look for a client's secret, do not show or link the variable it names.
