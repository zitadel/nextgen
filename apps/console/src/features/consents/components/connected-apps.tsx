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

import { revokeMyConsent } from "../api";
import { type Consent, clientLabel } from "../model";

/**
 * The apps and agents the person allowed to act for them, one row each: the
 * client as the consent screen named it, the scopes they granted, when they
 * first allowed it, and Revoke. Revoking ends every refresh token the client
 * holds for them, so it has to ask again at its next sign-in.
 *
 * `consents` is `undefined` when the read failed, which says so rather than
 * claiming the person connected nothing.
 */
export function ConnectedApps({
  consents,
  onRevoked,
}: {
  consents: Consent[] | undefined;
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
      {consents.map((consent) => (
        <ConnectedApp key={consent.id} consent={consent} onRevoked={onRevoked} />
      ))}
    </ul>
  );
}

function ConnectedApp({ consent, onRevoked }: { consent: Consent; onRevoked: () => void }) {
  const [confirming, setConfirming] = useState(false);
  const { name, url } = clientLabel(consent.client_id);
  const scopes = consent.scopes.length ? consent.scopes.join(", ") : "No scopes";

  return (
    <li className={METHOD_ROW}>
      <div className="flex min-w-0 flex-col">
        {/* A client document's host stands for it, as on the consent screen;
            the whole URL is one hover away. */}
        <span
          className={`text-foreground truncate text-sm font-medium ${url ? "" : "font-mono"}`}
          title={url ? consent.client_id : undefined}
        >
          {name}
        </span>
        <span className={`${METHOD_NOTE} truncate font-mono`}>{scopes}</span>
      </div>
      <div className="flex shrink-0 items-center gap-4">
        <span className={METHOD_NOTE}>Allowed {formatDate(consent.created_at)}</span>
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
        description="It can no longer renew its access, and has to ask you again the next time it signs in. A token it already holds stops working within minutes."
        cancel="Keep access"
        action="Revoke access"
        fallback="Could not revoke the app's access. Try again."
        onConfirm={async () => {
          await revokeMyConsent(consent.id);
          toast.success(`Revoked ${name}`);
          onRevoked();
        }}
      />
    </li>
  );
}
