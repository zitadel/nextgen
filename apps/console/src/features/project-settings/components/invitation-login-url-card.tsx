import { api } from "@/api/zitadel";
import { RenameCard } from "@/components/rename-card";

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
  return (
    <RenameCard
      id="invitation-login-url"
      title="Invitation login URL"
      description="Absolute URL of the app login page for user-activation invitation links. Required before inviting a user to activate."
      label="Login URL"
      value={value ?? ""}
      hint="Leave blank and save to clear it. The host must match a project origin, or be loopback."
      inputType="url"
      inputMode="url"
      placeholder="https://app.example.com/login"
      maxLength={2048}
      allowEmpty
      resetKey={projectId}
      onSave={async (url) => {
        await api.updateProject(projectId, {
          invitation_login_url: url === "" ? null : url,
        });
        await onSaved();
      }}
      errorFallback="Could not save the invitation login URL."
    />
  );
}
