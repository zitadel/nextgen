import { type FormEvent, type ReactNode, type RefObject, useId, useState } from "react";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import { toast } from "sonner";

import { api } from "@/api/zitadel";
import { FormError } from "@/components/form-error";
import { FORM_DIALOG_BODY, FormDialog, FormDialogFooter } from "@/components/form-dialog";
import type { PickerItem } from "@/components/search-picker";
import { Button } from "@/components/ui/button";
import { Field, FieldLabel } from "@/components/ui/field";
import { UserPicker } from "@/features/users/components/user-picker";
import { useSubmit } from "@/hooks/use-submit";

import { TeamPicker } from "./team-picker";

interface Named {
  id: string;
  name: string;
}

/**
 * Adds an existing user of the project to a team (#3413), where the Add user
 * drawer creates a new one in it.
 *
 * The picker leaves out the team's members where it can tell them apart.
 * `POST /teams/{team_id}/memberships` is idempotent: a user who is already a
 * member is answered with their membership, so one who slips through is no
 * error. The server decides who may add a member, and its refusal is shown as
 * it words it (ADR 030): the console has no read of what the caller may do.
 */
export function AddMemberDialog({
  team,
  open,
  onOpenChange,
  onAdded,
  returnFocus,
}: {
  team: Named;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Runs after the user was added. */
  onAdded: () => void | Promise<void>;
  /** The menu button that opened it, focused again on close. */
  returnFocus?: RefObject<HTMLElement | null>;
}) {
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title="Add existing user"
      description={`Add a user of this project to ${team.name} as an active member.`}
      width="sm"
      returnFocus={returnFocus}
    >
      <MembershipForm
        label="User"
        submitLabel="Add member"
        picker={(props) => <UserPicker {...props} excludeTeamId={team.id} />}
        membership={(user) => ({ team, user })}
        onAdded={onAdded}
        onClose={() => onOpenChange(false)}
      />
    </FormDialog>
  );
}

/**
 * The same write from the user's side: adds one user to a team picked from
 * the project's active teams. The picker leaves out the teams the user is
 * already on.
 */
export function AddToTeamDialog({
  user,
  open,
  onOpenChange,
  onAdded,
}: {
  user: Named;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Runs after the user was added. */
  onAdded: () => void | Promise<void>;
}) {
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title="Add to team"
      description={`Add ${user.name} to a team of this project.`}
      width="sm"
    >
      <MembershipForm
        label="Team"
        submitLabel="Add to team"
        picker={(props) => <TeamPicker {...props} excludeTeamsOf={user.id} />}
        membership={(team) => ({ team, user })}
        onAdded={onAdded}
        onClose={() => onOpenChange(false)}
      />
    </FormDialog>
  );
}

/** One picker and the membership write, shared by both dialogs. */
function MembershipForm({
  label,
  submitLabel,
  picker,
  membership,
  onAdded,
  onClose,
}: {
  label: string;
  submitLabel: string;
  picker: (props: {
    id: string;
    selected: PickerItem | undefined;
    onSelect: (picked: PickerItem) => void;
  }) => ReactNode;
  /** The team and the user a pick makes a membership of. */
  membership: (picked: PickerItem) => { team: Named; user: Named };
  onAdded: () => void | Promise<void>;
  onClose: () => void;
}) {
  const fieldId = useId();
  const projectId = useRequiredProjectScope();
  const [picked, setPicked] = useState<PickerItem>();
  const add = useSubmit(async () => {
    // Unreachable from the form, whose submit is disabled until something is
    // picked; it narrows the type.
    if (picked === undefined) return;
    const { team, user } = membership(picked);
    await api.createTeamMembership(projectId, team.id, { user_id: user.id });
    toast.success(`${user.name} added to ${team.name}`);
    await onAdded();
    onClose();
  }, "Could not add the member. Try again.");

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void add.run();
  }

  return (
    // `contents`: the form is here for Enter-to-submit, not as a layout box.
    <form className="contents" onSubmit={submit}>
      <div className={FORM_DIALOG_BODY}>
        <Field>
          <FieldLabel htmlFor={fieldId}>{label}</FieldLabel>
          {picker({
            id: fieldId,
            selected: picked,
            onSelect: (next) => {
              setPicked(next);
              add.clearError();
            },
          })}
        </Field>
        <FormError message={add.error} />
      </div>
      <FormDialogFooter>
        <Button
          type="button"
          variant="outline"
          className="px-2.5"
          onClick={onClose}
          disabled={add.pending}
        >
          Cancel
        </Button>
        <Button
          type="submit"
          className="px-2.5"
          loading={add.pending}
          disabled={picked === undefined}
        >
          {submitLabel}
        </Button>
      </FormDialogFooter>
    </form>
  );
}
