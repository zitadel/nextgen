import { useEffect, useState } from "react";

import { api } from "@/api/zitadel";
import { CARD_ACTION_BUTTON, DetailSection, FIELD_LABEL_RAIL } from "@/components/detail-page";
import { FormError } from "@/components/form-error";
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useSubmit } from "@/hooks/use-submit";

/**
 * The absolute app login URL used when minting `user_activation` invitation
 * links (root ADR 086). Empty clears it. The server validates the URL and that
 * its host matches a project origin (or loopback); a refusal's own message is
 * shown inline (ADR 030).
 */
export function InvitationLoginUrlCard({
  projectId,
  value,
  onSaved,
}: {
  projectId: string;
  /** The project's stored URL, or null/undefined when unset. */
  value: string | null | undefined;
  onSaved: () => void | Promise<void>;
}) {
  const stored = value ?? "";
  const [url, setUrl] = useState(stored);
  const trimmed = url.trim();
  const dirty = trimmed !== stored;
  const save = useSubmit(async () => {
    await api.updateProject(projectId, {
      invitation_login_url: trimmed === "" ? null : trimmed,
    });
    await onSaved();
  }, "Could not save the invitation login URL.");
  const { clearError } = save;

  useEffect(() => {
    setUrl(stored);
    clearError();
  }, [projectId, stored, clearError]);

  return (
    <DetailSection
      title="Invitation login URL"
      description="Absolute URL of the app login page for user-activation invitation links. Required before inviting a user to activate."
    >
      <div className="flex flex-col gap-4.5">
        <Field
          orientation="horizontal"
          className="flex-col items-stretch sm:flex-row sm:items-start"
        >
          <FieldLabel
            htmlFor="invitation-login-url"
            className={`flex-none! pt-2 ${FIELD_LABEL_RAIL}`}
          >
            Login URL
          </FieldLabel>
          <div className="flex min-w-0 flex-1 flex-col gap-1.5">
            <Input
              id="invitation-login-url"
              name="invitation-login-url"
              type="url"
              inputMode="url"
              placeholder="https://app.example.com/login"
              value={url}
              onChange={(event) => setUrl(event.target.value)}
              maxLength={2048}
              className="min-w-0"
            />
            <FieldDescription className="text-xs leading-4">
              Leave blank and save to clear it. The host must match a project origin, or be
              loopback.
            </FieldDescription>
          </div>
        </Field>
        <FormError message={save.error} />
        <div className="flex justify-end">
          <Button
            variant="secondary"
            size="sm"
            className={CARD_ACTION_BUTTON}
            onClick={() => void save.run()}
            disabled={!dirty}
            loading={save.pending}
          >
            Save
          </Button>
        </div>
      </div>
    </DetailSection>
  );
}
