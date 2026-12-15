import { toast } from "sonner";

import { api } from "@/api/zitadel";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import { ConfirmDialog } from "@/components/confirm-dialog";

/**
 * The confirmation behind a member row's `Remove` (#3413).
 *
 * `DELETE /teams/{team_id}/memberships/{user_id}` ends the membership and the
 * roles the team gave, and leaves the account, its sessions and its other
 * teams alone. The server refuses to remove a team's last active admin while
 * other members stay (`409 team.last_admin`, or `409 proj.last_owner` for a
 * team that owns a project), and the dialog shows that as it is worded.
 */
export function RemoveMemberDialog({
  team,
  user,
  open,
  onOpenChange,
  onRemoved,
}: {
  team: { id: string; name: string };
  user: { id: string; name: string };
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onRemoved: () => void | Promise<void>;
}) {
  const projectId = useRequiredProjectScope();
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={`Remove from ${team.name}?`}
      description={`${user.name} loses the roles this team gives. Their account stays active.`}
      action="Remove"
      fallback="Could not remove the member. Try again."
      onConfirm={async () => {
        await api.deleteTeamMembership(projectId, team.id, user.id);
        toast.success(`${user.name} removed from ${team.name}`);
        await onRemoved();
      }}
    />
  );
}
