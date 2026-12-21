import { useState } from "react";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { CARD_ACTION_BUTTON } from "@/components/detail-page";
import { Button } from "@/components/ui/button";
import {
  METHOD_NOTE,
  METHOD_ROW,
  MethodNote,
} from "@/features/authentication/components/sign-in-methods";
import { formatDate } from "@/lib/date";

import { revokeAllConnectedApps, revokeConnectedApp } from "@/features/consents/api";
import {
  type Consent,
  type ConnectedApp as App,
  type PersonalAccessToken,
  clientLabel,
  connectedApps,
} from "@/features/consents/model";

/**
 * The apps and agents the person allowed to act for them, one row per client:
 * the client as the consent screen named it, the scopes they granted it for
 * every API it asked for, when they first allowed it, the personal access
 * tokens it created, and Revoke. Revoking ends all of it, so the app has to
 * ask again at its next sign-in.
 *
 * `consents` is `undefined` when the read failed, which says so rather than
 * claiming the person connected nothing; `tokens` is `undefined` when the
 * person's personal access tokens could not be read.
 */
export function ConnectedApps({
  consents,
  tokens,
  onRevoked,
}: {
  consents: Consent[] | undefined;
  tokens: PersonalAccessToken[] | undefined;
  onRevoked: () => void;
}) {
  if (!consents?.length) {
    return (
      <MethodNote>
        {consents ? "You have not allowed any app to act for you." : "Could not be loaded"}
      </MethodNote>
    );
  }
  return (
    <ul className="flex flex-col">
      {connectedApps(consents, tokens).map((app) => (
        <ConnectedApp key={app.clientId} app={app} onRevoked={onRevoked} />
      ))}
    </ul>
  );
}

/**
 * Disconnects every app at once. Signing out leaves an app the person
 * connected working, so this is what a person does who thinks someone else
 * connected one: it reaches the apps the list above does not show too, those
 * that signed in without asking.
 */
export function DisconnectAllApps({ onRevoked }: { onRevoked: () => void }) {
  const [confirming, setConfirming] = useState(false);
  return (
    <div className={METHOD_ROW}>
      <div className="flex min-w-0 flex-col">
        <span className="text-foreground text-sm font-medium">Disconnect all apps</span>
        <span className={METHOD_NOTE}>
          Signing out does not disconnect an app. Do this if you think someone else connected one.
        </span>
      </div>
      <Button
        variant="outline"
        size="sm"
        className={CARD_ACTION_BUTTON}
        onClick={() => setConfirming(true)}
      >
        Disconnect all
      </Button>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="Disconnect all apps?"
        description="Every app and agent that stays signed in as you loses its access and has to ask you again, including apps that never asked you to allow them. Your personal access tokens and your own sign-ins are not affected."
        cancel="Keep access"
        action="Disconnect all"
        fallback="Could not disconnect your apps. Try again."
        onConfirm={async () => {
          await revokeAllConnectedApps();
          toast.success("Disconnected all apps");
          onRevoked();
        }}
      />
    </div>
  );
}

function ConnectedApp({ app, onRevoked }: { app: App; onRevoked: () => void }) {
  const [confirming, setConfirming] = useState(false);
  const { name, url } = clientLabel(app.clientId);
  const scopes = app.scopes.length ? app.scopes.join(", ") : "No scopes";

  return (
    <li className={METHOD_ROW}>
      <div className="flex min-w-0 flex-col">
        {/* A client document's host stands for it, as on the consent screen;
            the whole URL is one hover away. */}
        <span
          className={`text-foreground truncate text-sm font-medium ${url ? "" : "font-mono"}`}
          title={url ? app.clientId : undefined}
        >
          {name}
        </span>
        {/* Wraps rather than clips: the person reads all of it before
            deciding to revoke. */}
        <span className={`${METHOD_NOTE} font-mono break-words`}>{scopes}</span>
        {app.tokens?.length ? (
          <span className={METHOD_NOTE}>Created {tokenCount(app.tokens.length)}</span>
        ) : null}
      </div>
      <div className="flex shrink-0 items-center gap-4">
        <span className={METHOD_NOTE}>Allowed {formatDate(app.allowedAt)}</span>
        <Button
          variant="outline"
          size="sm"
          className={CARD_ACTION_BUTTON}
          aria-label={`Revoke ${name}`}
          onClick={() => setConfirming(true)}
        >
          Revoke
        </Button>
      </div>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={`Revoke ${name}?`}
        description={revokeDescription(app)}
        cancel="Keep access"
        action="Revoke access"
        fallback="Could not revoke the app's access. Try again."
        onConfirm={async () => {
          await revokeConnectedApp(app);
          toast.success(`Revoked ${name}`);
          onRevoked();
        }}
      />
    </li>
  );
}

/**
 * What Revoke ends, said before the person confirms: the app's renewal and
 * every approval, its personal access tokens, and an access token it already
 * holds, which outlives the revoke by minutes.
 */
function revokeDescription(app: App): string {
  const ends =
    "It can no longer renew its access, and has to ask you again the next time it signs in. An access token it already holds stops working within minutes.";
  if (app.tokens === undefined) {
    return `${ends} Your personal access tokens could not be read: any this app created keep working.`;
  }
  const names = app.tokens.map((token) => token.name).join(", ");
  if (app.tokens.length === 1) {
    return `${ends} The personal access token it created (${names}) is revoked with it.`;
  }
  if (app.tokens.length) {
    return `${ends} The ${app.tokens.length} personal access tokens it created (${names}) are revoked with it.`;
  }
  return ends;
}

function tokenCount(n: number): string {
  return n === 1 ? "1 personal access token" : `${n} personal access tokens`;
}
