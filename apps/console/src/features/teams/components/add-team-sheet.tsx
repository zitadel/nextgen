import { type ReactNode, type RefObject, useState } from "react";
import { toast } from "sonner";

import { api } from "@/api/zitadel";
import { FormSheet, FormSheetForm } from "@/components/form-sheet";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useSubmit } from "@/hooks/use-submit";
import { useRequiredProjectScope } from "@/features/projects/project-scope";

/**
 * The Add team drawer.
 *
 * `POST /teams` takes a single `name`, and the design asks for exactly that —
 * one field, so this is not schema-driven the way the Add user drawer is. The
 * right-side sheet is D15 (adding a resource opens a drawer from the right).
 */
export function AddTeamSheet({
  children,
  open,
  onOpenChange,
  returnFocus,
  onCreated,
}: {
  /** The trigger — the Teams toolbar's `Add` button. Without one, `open` opens it. */
  children?: ReactNode;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** What holds focus once it closes, for an opener that is no trigger. */
  returnFocus?: RefObject<HTMLElement | null>;
  /** Called with the new team after a successful create, so the caller can refresh or open it. */
  onCreated: (team: { id: string }) => void | Promise<void>;
}) {
  return (
    <FormSheet trigger={children} open={open} onOpenChange={onOpenChange} returnFocus={returnFocus}>
      {(close) => <AddTeamForm onCreated={onCreated} onClose={close} />}
    </FormSheet>
  );
}

function AddTeamForm({
  onCreated,
  onClose,
}: {
  onCreated: (team: { id: string }) => void | Promise<void>;
  onClose: () => void;
}) {
  const projectId = useRequiredProjectScope();
  const [name, setName] = useState("");

  // ADR 030 makes the payload's `message` the human-facing string — most
  // importantly the 409 when the name is already taken, since `name` is unique
  // within the project.
  const create = useSubmit(async () => {
    const team = await api.createTeam({ name: name.trim() }, { project_id: projectId });
    // Raised here, once per create, so every entry point (list, search palette,
    // team switcher) toasts without each caller doing it.
    toast.success(`${team.name} added`);
    await onCreated(team);
    onClose();
  }, "Could not create the team.");

  return (
    <FormSheetForm
      title="Add team"
      submitLabel="Add team"
      canSubmit={name.trim() !== ""}
      pending={create.pending}
      error={create.error}
      onSubmit={() => void create.run()}
      onClose={onClose}
    >
      <Field>
        <FieldLabel htmlFor="team-name">Team name</FieldLabel>
        <Input
          id="team-name"
          name="team-name"
          value={name}
          onChange={(event) => setName(event.target.value)}
          placeholder="eg. Acme"
          autoFocus
          required
          maxLength={200}
        />
      </Field>
    </FormSheetForm>
  );
}
