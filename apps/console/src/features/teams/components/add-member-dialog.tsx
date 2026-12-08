import { type FormEvent, type ReactNode, useId, useState } from "react";
import { toast } from "sonner";

import { api } from "@/api/zitadel";
import { FormError } from "@/components/form-error";
import { FORM_DIALOG_BODY, FormDialog, FormDialogFooter } from "@/components/form-dialog";
import { Button } from "@/components/ui/button";
import { Field, FieldLabel } from "@/components/ui/field";
import { type PickedUser, UserPicker } from "@/features/users/components/user-picker";
import { useSubmit } from "@/hooks/use-submit";

/**
 * Adds an existing user of the project to a team (#3413), where Add user
 * creates a new one in it.
 *
 * The picker leaves out the team's members where it can tell them apart.
 * `POST /teams/{team_id}/memberships` is idempotent: a user who is already a
 * member is answered with their membership, so one who slips through is no
 * error. The
 * server decides who may add a member, and its refusal is shown as it words
 * it (ADR 030): the console has no read of what the caller may do.
 */
export function AddMemberDialog({
  children,
  team,
  onAdded,
}: {
  /** The button that opens the dialog. */
  children: ReactNode;
  team: { id: string; name: string };
  /** Runs after the user was added. */
  onAdded: () => void | Promise<void>;
}) {
  const [open, setOpen] = useState(false);
  return (
    <FormDialog
      open={open}
      onOpenChange={setOpen}
      trigger={children}
      title="Add member"
      description={`Add a user of this project to ${team.name}.`}
      width="sm"
    >
      <AddMemberForm team={team} onAdded={onAdded} onClose={() => setOpen(false)} />
    </FormDialog>
  );
}

function AddMemberForm({
  team,
  onAdded,
  onClose,
}: {
  team: { id: string; name: string };
  onAdded: () => void | Promise<void>;
  onClose: () => void;
}) {
  const userId = useId();
  const [user, setUser] = useState<PickedUser | undefined>(undefined);
  const add = useSubmit(async () => {
    // Unreachable from the form, whose submit is disabled until a user is
    // picked; it narrows the type.
    if (!user) return;
    await api.createTeamMembership(team.id, { user_id: user.id });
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
          <FieldLabel htmlFor={userId}>User</FieldLabel>
          <UserPicker
            id={userId}
            excludeTeamId={team.id}
            selected={user}
            onSelect={(picked) => {
              setUser(picked);
              add.clearError();
            }}
          />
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
        <Button type="submit" className="px-2.5" loading={add.pending} disabled={!user}>
          Add member
        </Button>
      </FormDialogFooter>
    </form>
  );
}
