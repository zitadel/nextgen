import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { toast } from "sonner";

import { trackEvent } from "@/addon/analytics";
import { api } from "@/api/zitadel";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { FormError } from "@/components/form-error";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { createUserActivationInvitation } from "@/features/invitations/api";
import { InvitationCreatedDialog } from "@/features/invitations/components/invitation-created";
import {
  analyticsRole,
  type CreatedInvitation,
  describeExpiry,
  effectiveStatus,
  type Invitation,
} from "@/features/invitations/model";
import { useSubmit } from "@/hooks/use-submit";

/**
 * Invite-to-activate controls on a user's Authentication tab when they have no
 * durable sign-in method (root ADR 086 user_activation amendment): mint a
 * copy-link, replace a pending one, or cancel it.
 */
export function UserActivationInvite({
  projectId,
  projectName,
  invitationLoginUrl,
  userId,
  pending,
  onChanged,
}: {
  projectId: string;
  projectName: string;
  /** Absolute login URL for activation links; unset blocks creating one. */
  invitationLoginUrl: string | null | undefined;
  userId: string;
  pending: Invitation | undefined;
  onChanged: () => void | Promise<void>;
}) {
  const [created, setCreated] = useState<CreatedInvitation | undefined>(undefined);
  const [dialog, setDialog] = useState<"replace" | "cancel" | undefined>(undefined);
  const loginUrlSet = Boolean(invitationLoginUrl?.trim());

  const invite = useSubmit(async () => {
    setCreated(await createUserActivationInvitation(projectId, { userId }));
    await onChanged();
  }, "Could not create the activation invitation.");

  const closeDialog = (open: boolean) => {
    if (!open) setDialog(undefined);
  };

  return (
    <>
      {pending && effectiveStatus(pending) === "pending" ? (
        <PendingInvite
          pending={pending}
          onReplace={() => setDialog("replace")}
          onCancel={() => setDialog("cancel")}
        />
      ) : (
        <InviteOffer
          loginUrlSet={loginUrlSet}
          pending={invite.pending}
          error={invite.error}
          onInvite={() => void invite.run()}
          onClearError={invite.clearError}
        />
      )}

      <ConfirmDialog
        open={dialog === "replace"}
        onOpenChange={closeDialog}
        variant="default"
        title="Replace activation invitation?"
        description="The current link will stop working. The new link will be shown only once and expires in 72 hours."
        action="Replace invitation"
        fallback="Could not replace the invitation. Try again."
        onConfirm={async () => {
          if (!pending) return;
          setCreated(
            await createUserActivationInvitation(projectId, {
              userId,
              replaces: pending.id,
            }),
          );
          await onChanged();
        }}
      />

      <ConfirmDialog
        open={dialog === "cancel"}
        onOpenChange={closeDialog}
        title="Cancel activation invitation?"
        description="This invitation link will stop working."
        cancel="Keep invitation"
        action="Cancel invitation"
        fallback="Could not cancel the invitation. Try again."
        onConfirm={async () => {
          if (!pending) return;
          await api.cancelInvitation(pending.id, { project_id: projectId });
          trackEvent("invitation_cancelled", {
            role: analyticsRole(pending),
            invitation_journey_id: pending.journey_id,
          });
          toast.success("Invitation cancelled");
          await onChanged();
        }}
      />

      <InvitationCreatedDialog
        projectName={projectName}
        created={created}
        onClose={() => setCreated(undefined)}
      />
    </>
  );
}

function PendingInvite({
  pending,
  onReplace,
  onCancel,
}: {
  pending: Invitation;
  onReplace: () => void;
  onCancel: () => void;
}) {
  return (
    <span className="flex flex-col gap-2">
      <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <Badge variant="secondary">Pending</Badge>
        <span className="text-muted-foreground text-xs leading-4">
          {describeExpiry(pending.expires_at)}
        </span>
      </span>
      <span className="flex flex-wrap gap-2">
        <Button type="button" variant="secondary" size="sm" onClick={onReplace}>
          Replace
        </Button>
        <Button type="button" variant="outline" size="sm" onClick={onCancel}>
          Cancel
        </Button>
      </span>
    </span>
  );
}

function InviteOffer({
  loginUrlSet,
  pending,
  error,
  onInvite,
  onClearError,
}: {
  loginUrlSet: boolean;
  pending: boolean;
  error: string | undefined;
  onInvite: () => void;
  onClearError: () => void;
}) {
  if (!loginUrlSet) {
    return (
      <span className="text-muted-foreground text-sm leading-5">
        Set the{" "}
        <Link
          to="/project/general"
          className="text-foreground underline-offset-2 hover:underline"
          onClick={onClearError}
        >
          invitation login URL
        </Link>{" "}
        in project settings before inviting this user to activate.
      </span>
    );
  }
  return (
    <span className="flex flex-col gap-2">
      <span className="text-muted-foreground text-sm leading-5">
        This user has no sign-in method yet. Invite them to set a password or passkey.
      </span>
      <span>
        <Button type="button" size="sm" loading={pending} onClick={onInvite}>
          Invite to activate
        </Button>
      </span>
      <FormError message={error} />
    </span>
  );
}
