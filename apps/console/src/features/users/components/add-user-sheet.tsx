import { Link } from "@tanstack/react-router";
import { type ReactNode, useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import { toast } from "sonner";

import { api } from "@/api/zitadel";
import { FormSheet, FormSheetForm, SHEET_SECTION } from "@/components/form-sheet";
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Separator } from "@/components/ui/separator";
import { createUserActivationInvitation } from "@/features/invitations/api";
import {
  CREATED_DESCRIPTION,
  CREATED_TITLE,
  InvitationCreated,
} from "@/features/invitations/components/invitation-created";
import type { CreatedInvitation } from "@/features/invitations/model";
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
 * After a successful create, the drawer offers an activation invite for the new
 * user (root ADR 086), then shows the one-shot link to copy.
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
  team,
  open: openProp,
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
  // Own the open bit when the caller does not, so this sheet can intercept
  // Escape / backdrop without stealing FormSheet's uncontrolled path.
  const [openState, setOpenState] = useState(false);
  const open = openProp ?? openState;
  const setOpen = onOpenChange ?? setOpenState;

  // Creation is reported as soon as POST /users succeeds. Escape / backdrop /
  // header X still settle through the same once-only path so the Users list
  // cannot stay stale if create's notify races with dismiss.
  const createdId = useRef<string | undefined>(undefined);
  const completed = useRef(false);

  const notifyCreated = useCallback(
    async (userId: string) => {
      if (completed.current) return;
      completed.current = true;
      await onCreated({ id: userId });
    },
    [onCreated],
  );

  const handleOpenChange = useCallback(
    (next: boolean) => {
      if (next) {
        createdId.current = undefined;
        completed.current = false;
        setOpen(true);
        return;
      }
      const id = createdId.current;
      if (id && !completed.current) {
        void notifyCreated(id).finally(() => setOpen(false));
        return;
      }
      setOpen(false);
    },
    [notifyCreated, setOpen],
  );

  return (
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
    </FormSheet>
  );
}

type Step =
  | { kind: "form" }
  | {
      kind: "invite";
      userId: string;
      projectName: string;
      /** Present when `getProject` succeeded; absent means the read failed. */
      invitationLoginUrl?: string | null;
      /** False when `getProject` failed — not the same as an empty login URL. */
      projectReadable: boolean;
    }
  | {
      kind: "created";
      userId: string;
      projectName: string;
      created: CreatedInvitation;
    };

function AddUserForm({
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
  onClose: () => void;
}) {
  const projectId = useRequiredProjectScope();
  const teamFieldId = useId();
  const [schemas, setSchemas] = useState<SchemaOption[] | undefined>(undefined);
  const [schemaId, setSchemaId] = useState<string | undefined>(undefined);
  const [loadError, setLoadError] = useState<string | undefined>(undefined);
  const [step, setStep] = useState<Step>({ kind: "form" });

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

  const finish = useCallback(
    async (userId: string) => {
      await notifyCreated(userId);
      onClose();
    },
    [notifyCreated, onClose],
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
    // Remember first, then notify: Escape / backdrop during the invite steps
    // can settle through the same once-only path if this notify is still in
    // flight.
    onUserCreated(user.id);
    await notifyCreated(user.id);
    // Offer activation next: the project name and login URL come from the
    // same read so a missing URL can point at settings before minting. A
    // failed read is not "URL unset" — keep the invite offer and let the
    // server's ErrInvitationLoginURLRequired speak if needed.
    const project = await api.getProject(projectId).catch(() => undefined);
    setStep({
      kind: "invite",
      userId: user.id,
      projectName: project?.name ?? projectId,
      projectReadable: project !== undefined,
      invitationLoginUrl: project?.invitation_login_url,
    });
  }, "Could not create the user.");

  const invite = useSubmit(async () => {
    if (step.kind !== "invite") return;
    const created = await createUserActivationInvitation(projectId, { userId: step.userId });
    // The user detail behind this sheet (search palette) already navigated
    // on create; refresh so it shows the pending invite instead of minting again.
    await refreshCreated(step.userId);
    setStep({
      kind: "created",
      userId: step.userId,
      projectName: step.projectName,
      created,
    });
  }, "Could not create the activation invitation.");

  const { clearError } = create;
  const selectSchema = useCallback(
    (next: string) => {
      setSchemaId(next);
      setLoadError(undefined);
      clearError();
    },
    [clearError],
  );

  if (step.kind === "created") {
    return (
      <FormSheetForm
        title={CREATED_TITLE}
        submitLabel="Done"
        canSubmit
        pending={false}
        error={undefined}
        onSubmit={() => void finish(step.userId)}
        onClose={() => void finish(step.userId)}
      >
        <div className={SHEET_SECTION}>
          <p className="text-muted-foreground text-sm leading-5">{CREATED_DESCRIPTION}</p>
          <InvitationCreated projectName={step.projectName} created={step.created} />
        </div>
      </FormSheetForm>
    );
  }

  if (step.kind === "invite") {
    const projectUnread = !step.projectReadable;
    const loginUrlSet = Boolean(step.invitationLoginUrl?.trim());
    // Offer mint when the URL is set, or when the project could not be read —
    // the server refuses a missing URL. Only a confirmed empty URL blocks mint.
    const canInvite = loginUrlSet || projectUnread;
    return (
      <FormSheetForm
        title="Invite to activate"
        submitLabel={canInvite ? "Invite to activate" : "Done"}
        canSubmit
        pending={invite.pending}
        error={invite.error}
        onSubmit={() => {
          if (canInvite) void invite.run();
          else void finish(step.userId);
        }}
        onClose={() => void finish(step.userId)}
      >
        <div className={SHEET_SECTION}>
          {canInvite ? (
            <>
              <p className="text-muted-foreground text-sm leading-5">
                {projectUnread
                  ? "The user was created with no sign-in method. The project could not be read to check the invitation login URL; you can still invite, and the server will refuse if it is unset."
                  : "The user was created with no sign-in method. Invite them to set a password or passkey with a one-shot link."}
              </p>
              <div>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={invite.pending}
                  onClick={() => void finish(step.userId)}
                >
                  Skip
                </Button>
              </div>
            </>
          ) : (
            <p className="text-muted-foreground text-sm leading-5">
              The user was created. Set the{" "}
              <Link
                to="/project/general"
                className="text-foreground underline-offset-2 hover:underline"
                onClick={() => void finish(step.userId)}
              >
                invitation login URL
              </Link>{" "}
              in project settings, then invite them from the user&apos;s Authentication tab.
            </p>
          )}
        </div>
      </FormSheetForm>
    );
  }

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
