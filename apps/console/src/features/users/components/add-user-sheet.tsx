<<<<<<< HEAD
import { Link } from "@tanstack/react-router";
import { type ReactNode, useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
=======
import { type ReactNode, useCallback, useEffect, useMemo, useState } from "react";
>>>>>>> c22c2290f (refactor(console): keep activation invites on user Authentication tab)
import { toast } from "sonner";

import { api } from "@/api/zitadel";
import { FormSheet, FormSheetForm, SHEET_SECTION } from "@/components/form-sheet";
<<<<<<< HEAD
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
=======
import { Field, FieldLabel } from "@/components/ui/field";
>>>>>>> c22c2290f (refactor(console): keep activation invites on user Authentication tab)
import { Separator } from "@/components/ui/separator";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import { fetchAllSchemas } from "@/features/schemas/api";
import { SchemaFields, type SchemaFieldsLayout } from "@/features/schemas/components/schema-fields";
import { type SchemaOption, SchemaPicker } from "@/features/schemas/components/schema-picker";
import { schemaDisplayName, schemaFields, schemaPropertyNames } from "@/features/schemas/model";
import {
  draftValue,
  formRoot,
  newDraft,
  unwritableMessage,
  unwritableRequired,
} from "@/features/schemas/schema-form";
import { useSchemaForm } from "@/features/schemas/use-schema-form";
import { useSubmit } from "@/hooks/use-submit";
import { TEAM_RELATION_FIELD, type TeamUserRelation } from "@/features/users/api";
import { userIdentity } from "@/features/users/model";
import { describeError } from "@/lib/api-error";

// The design wraps the label in a row so a marker can sit beside it, rather
// than appending to the label text itself.
const LABEL_ROW = "flex w-full flex-wrap items-center gap-2";

const SHEET_LAYOUT: SchemaFieldsLayout = { orientation: "vertical", labelRow: LABEL_ROW };

/**
 * The Add user drawer.
 *
 * The form is **schema-driven**: `POST /users` takes an `attributes` object
 * validated against the user schema named in `schema`, so the controls below are
 * built from the chosen schema's `properties` rather than hardcoded. That is the
 * whole point of the screen — a project with a `minimal` schema asks only for an
 * email, a `business` one also asks for names and a company.
 *
 * After a successful create the sheet closes and reports the new user; activation
 * invites are minted from the user's Authentication tab (`UserActivationInvite`),
 * not here (root ADR 086).
 *
 * The design also specifies a "Projects (optional)" block granting the new user
 * project roles. It is deliberately omitted rather than mocked: design removed
 * the project selector from the MVP (design decisions log D6, 2026-07-31) and
 * the grant endpoints do not exist (#419).
 *
 * Opened from a team, the drawer adds the user to it in the relation the team
 * page shows (ADR 024): `team` is shown read-only, and the create carries it
 * as `team_id` for a member, or as `lifecycle_owner_team_id` for a user the
 * team owns, who the server makes a member too.
 */
/** A team, and the relation its page adds the new user in. */
export interface AddUserTeam {
  id: string;
  name: string;
  relation: TeamUserRelation;
}

export function AddUserSheet({
  children,
<<<<<<< HEAD
  team,
  open: openProp,
=======
  open,
>>>>>>> c22c2290f (refactor(console): keep activation invites on user Authentication tab)
  onOpenChange,
  onCreated,
}: {
  /** The trigger — the Users toolbar's `Add` button. Without one, `open` opens it. */
  children?: ReactNode;
  /** The team the new user is added to, when the drawer is opened from one. */
  team?: AddUserTeam;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** Called with the new user after a successful create, so the caller can refresh or open them. */
  onCreated: (user: { id: string }) => void | Promise<void>;
}) {
  return (
<<<<<<< HEAD
    <FormSheet trigger={children} open={open} onOpenChange={handleOpenChange}>
      {(close) => (
        <AddUserForm
          team={team}
          onUserCreated={(id) => {
            createdId.current = id;
          }}
          notifyCreated={notifyCreated}
          refreshCreated={(userId) => onCreated({ id: userId })}
          onClose={close}
        />
      )}
=======
    <FormSheet trigger={children} open={open} onOpenChange={onOpenChange}>
      {(close) => <AddUserForm onCreated={onCreated} onClose={close} />}
>>>>>>> c22c2290f (refactor(console): keep activation invites on user Authentication tab)
    </FormSheet>
  );
}

function AddUserForm({
<<<<<<< HEAD
  team,
  notifyCreated,
  refreshCreated,
  onUserCreated,
  onClose,
}: {
  team?: AddUserTeam;
  /** Reports the new user to the list exactly once. */
  notifyCreated: (userId: string) => void | Promise<void>;
  /**
   * Refreshes the caller after an activation invite is minted (e.g. the user
   * detail page already opened behind this sheet from search). Unlike
   * `notifyCreated`, this may run again after create already notified.
   */
  refreshCreated: (userId: string) => void | Promise<void>;
  /** Remembers the id as soon as create succeeds, before the invite step. */
  onUserCreated: (userId: string) => void;
=======
  onCreated,
  onClose,
}: {
  onCreated: (user: { id: string }) => void | Promise<void>;
>>>>>>> c22c2290f (refactor(console): keep activation invites on user Authentication tab)
  onClose: () => void;
}) {
  const projectId = useRequiredProjectScope();
  const teamFieldId = useId();
  const [schemas, setSchemas] = useState<SchemaOption[] | undefined>(undefined);
  const [schemaId, setSchemaId] = useState<string | undefined>(undefined);
  const [loadError, setLoadError] = useState<string | undefined>(undefined);

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      try {
        // One option per schema, not per edit: a superseded revision is not
        // something a new user should be created against, and offering the
        // same schema once per revision reads as duplicates.
        const options = (await fetchAllSchemas(projectId)).map(
          ({ id, schema }) =>
            ({
              id,
              schema,
              name: schemaDisplayName(schema, id),
              keywords: schemaPropertyNames(schema),
            }) satisfies SchemaOption,
        );
        if (cancelled) return;
        setSchemas(options);
        // Preselect when there is no choice to make (the common case: one
        // project-wide schema), matching the design's preselected picker.
        const only = options.length === 1 ? options[0] : undefined;
        if (only) setSchemaId(only.id);
      } catch (cause) {
        if (!cancelled) setLoadError(describeError(cause, "Could not load user schemas."));
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [projectId]);

  const selected = schemas?.find((option) => option.id === schemaId);
  const root = useMemo(() => formRoot(selected ? schemaFields(selected.schema) : []), [selected]);
  // Values are keyed by property name and schemas do not share a namespace, so a
  // leftover value could be written to a property the new schema never declared.
  // A new schema starts a new draft rather than merging.
  const blank = useMemo(() => newDraft(root), [root]);
  const form = useSchemaForm(root, blank, "create");
  // Nothing this form sends can satisfy these, so say so rather than let it try.
  const unwritable = useMemo(
    () => unwritableRequired(root, form.draft, "create"),
    [root, form.draft],
  );

  const create = useSubmit(async () => {
    if (!selected) return;
    // Built from the field descriptors rather than the raw values so a
    // property's declared type survives (`attributeValue`).
    const attributes = draftValue(root, form.draft, "create") as Record<string, unknown>;
    let user: { id: string } & Record<string, unknown>;
    try {
      user = await api.createUser(
        { schema: selected.id, attributes },
        {
          project_id: projectId,
          ...(team ? { [TEAM_RELATION_FIELD[team.relation]]: team.id } : {}),
        },
      );
    } catch (cause) {
      form.applyServerError(cause);
      throw cause;
    }
    // Raised here, once per create, so every entry point (list, search palette)
    // toasts without each caller doing it. The root-mounted toaster outlives a
    // caller that navigates to the new user.
    toast.success(`${userIdentity(user)} added`);
    await onCreated(user);
    onClose();
  }, "Could not create the user.");

  const { clearError } = create;
  const selectSchema = useCallback(
    (next: string) => {
      setSchemaId(next);
      setLoadError(undefined);
      clearError();
    },
    [clearError],
  );

  return (
    <FormSheetForm
      title="Add user"
      submitLabel="Add user"
      canSubmit={Boolean(selected) && unwritable.length === 0}
      pending={create.pending}
      error={create.error ?? loadError ?? unwritableMessage(unwritable, "add this user")}
      noValidate
      onSubmit={() => {
        setLoadError(undefined);
        if (form.attemptSubmit()) void create.run();
      }}
      onClose={onClose}
    >
      <div className={SHEET_SECTION}>
        {team && (
          <Field>
            <div className={LABEL_ROW}>
              <FieldLabel htmlFor={teamFieldId}>
                {team.relation === "owned" ? "Lifecycle owner" : "Team"}
              </FieldLabel>
            </div>
            {/* Read-only, not a picker: the drawer was opened from this team. */}
            <Input id={teamFieldId} value={team.name} readOnly disabled />
            {team.relation === "owned" && (
              <FieldDescription>
                The team owns this account: deactivating the team deactivates the user.
              </FieldDescription>
            )}
          </Field>
        )}
        <Field>
          <div className={LABEL_ROW}>
            <FieldLabel>User schema</FieldLabel>
          </div>
          <SchemaPicker
            id="user-schema"
            schemas={schemas}
            selected={selected}
            onSelect={selectSchema}
          />
        </Field>
        <Separator />
        <SchemaFields
          key={selected?.id}
          root={root}
          draft={form.draft}
          onChange={form.setDraft}
          form={form.controls}
          layout={SHEET_LAYOUT}
          disabled={create.pending}
        />
      </div>
    </FormSheetForm>
  );
}
