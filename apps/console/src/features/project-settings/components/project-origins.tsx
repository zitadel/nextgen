import { IdText } from "@/components/id-text";
import { ExternalLink, Plus } from "lucide-react";
import { type FormEvent, type ReactNode, useId, useState } from "react";
import { toast } from "sonner";

import { api } from "@/api/zitadel";
import {
  CARD_ACTION_BUTTON,
  DETAIL_VALUE_EMPTY,
  DetailRow,
  DetailRows,
  DetailSection,
} from "@/components/detail-page";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { FORM_DIALOG_BODY, FormDialog, FormDialogFooter } from "@/components/form-dialog";
import { OriginLink } from "@/components/origin-link";
import { RadioBox } from "@/components/radio-box";
import { ROW_COPY, RowMenu } from "@/components/resource-list";
import { Button } from "@/components/ui/button";
import { CopyButton } from "@/components/ui/copy-button";
import { DropdownMenuItem, DropdownMenuSeparator } from "@/components/ui/dropdown-menu";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { RadioGroup } from "@/components/ui/radio-group";
import { useSubmit } from "@/hooks/use-submit";
import { describeError } from "@/lib/api-error";
import { IssuerLossAlert } from "@/features/configuration/components/issuer-loss-alert";
import { OAUTH_SERVER, OAuthStatusBadge } from "@/features/configuration/components/oauth-status";
import { type OAuthState, type OriginIssuer, originIssuer } from "@/features/configuration/oauth";
import type { OriginIssuersRead } from "@/features/project-settings/api";
import { isOAuthServerEnabled } from "@/runtime/runtime";

type Origin = Awaited<ReturnType<typeof api.getProject>>["origins"][number];
type OriginKind = Origin["kind"];

/** The kinds in the order the form offers them and the rows take. */
const KINDS: OriginKind[] = ["primary", "preview"];

/** What each kind is called, as a row's label and a box's title. */
const KIND_LABEL: Record<OriginKind, string> = {
  primary: "Primary",
  preview: "Preview",
};

/** What each kind is for, on its box. */
const KIND_SUMMARY: Record<OriginKind, string> = {
  primary: "Your app's live URL",
  preview: "A pattern for preview URLs, which deploys do not reach",
};

const KIND_PLACEHOLDER: Record<OriginKind, string> = {
  primary: "eg. https://app.acme.com",
  preview: "eg. https://*.preview.acme.com",
};

/** What each kind admits, under the URL field. */
const KIND_HINT: Record<OriginKind, string> = {
  primary: "The exact URL your app is served from, with no path.",
  preview: "Use * for the part that changes, like branch names.",
};

/**
 * The project's origins: one row per pattern, its kind beside it, with an add,
 * an edit and a remove.
 *
 * The rows come with the project (`origins` on `project-response`), so this
 * section needs no read of its own. Each change is a request per pattern,
 * after which `onChanged` reloads the page's data: the list follows the
 * record rather than the console's idea of it.
 *
 * **The server owns the rules.** A primary pattern must be an exact URL and a
 * preview pattern may hold one wildcard label, but neither is checked here:
 * the form sends what was typed and shows the refusal's own message inline
 * (ADR 030), so the console never forks the validation.
 *
 * **OAuth is the live configuration's setting**, one for every primary
 * origin, so it is a row of its own over them, and nothing here changes it. A
 * primary origin shows the issuer URL the SDK proxy serves and its metadata
 * while the live configuration is served on it with OAuth on, or that it is
 * not served until the next deploy.
 * An edit or a remove that ends an issuer says so before it is confirmed. A
 * preview origin is never an issuer.
 *
 * **An empty list is a state, not a gap.** The API admits only loopback origins
 * until the first pattern is added, so the line in place of the rows says so.
 */
export function ProjectOrigins({
  projectId,
  origins,
  issuers,
  onChanged,
}: {
  projectId: string;
  origins: Origin[];
  /** What the primary origins answer as issuers. */
  issuers: OriginIssuersRead;
  /** Called after an origin was added, changed or removed, to reload the page's data. */
  onChanged: () => void;
}) {
  const [addOpen, setAddOpen] = useState(false);
  const rows = sortOrigins(origins);
  const oauth = oauthStatus(rows, issuers);
  const list = (
    <DetailRows as="ul">
      {rows.map((origin) => (
        <OriginRow
          key={origin.pattern}
          projectId={projectId}
          origin={origin}
          issuer={
            origin.kind !== "primary" || typeof issuers === "string"
              ? undefined
              : originIssuer(issuers, origin.pattern)
          }
          last={rows.length === 1}
          onChanged={onChanged}
        />
      ))}
    </DetailRows>
  );
  return (
    <DetailSection
      title="Origins"
      titleId="project-origins"
      role="region"
      aria-labelledby="project-origins"
    >
      {rows.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          No origins yet. Only a loopback origin is admitted until the first pattern is added.
        </p>
      ) : (
        // The status leads the origins without being one: a row over their list.
        <DetailRows>
          {oauth && (
            <DetailRow align="center" label={OAUTH_SERVER}>
              {oauth === "server_off" ? (
                <span className={DETAIL_VALUE_EMPTY}>Off on this server</span>
              ) : (
                <OAuthStatusBadge state={oauth} />
              )}
            </DetailRow>
          )}
          {list}
        </DetailRows>
      )}
      <div className="flex justify-end">
        <OriginDialog
          projectId={projectId}
          open={addOpen}
          onOpenChange={setAddOpen}
          onChanged={onChanged}
          trigger={
            <Button variant="outline" size="sm" className={CARD_ACTION_BUTTON}>
              <Plus aria-hidden />
              Add origin
            </Button>
          }
        />
      </div>
    </DetailSection>
  );
}

/**
 * The OAuth setting of the live configuration, while it is served on a
 * primary origin the project lists: a renamed or removed origin stays among
 * the origins the last apply reached. `undefined` for a project with no
 * primary origin, and for the platform project. While the server runs
 * without OAuth, that stands in for it.
 */
function oauthStatus(
  origins: Origin[],
  issuers: OriginIssuersRead,
): OAuthState | "server_off" | undefined {
  const primary = origins.filter((origin) => origin.kind === "primary");
  if (issuers === "platform" || primary.length === 0) return undefined;
  if (!isOAuthServerEnabled()) return "server_off";
  if (issuers === "unreadable") return "unknown";
  const { live } = issuers;
  return primary.some((origin) => live?.origins.includes(origin.pattern)) ? live?.oauth : undefined;
}

/** Primary patterns first, then by pattern, so a project's live origins lead. */
function sortOrigins(origins: Origin[]): Origin[] {
  return [...origins].sort(
    (a, b) => KINDS.indexOf(a.kind) - KINDS.indexOf(b.kind) || a.pattern.localeCompare(b.pattern),
  );
}

/**
 * One origin: the kind as its label, the pattern as a link with a copy, and
 * the row menu holding Edit and Remove. A pattern with a wildcard
 * opens nothing, so it is drawn as text in the link's place rather than as a
 * dead link.
 */
function OriginRow({
  projectId,
  origin,
  issuer,
  last,
  onChanged,
}: {
  projectId: string;
  origin: Origin;
  /** What a primary origin shows as an issuer (`originIssuer`); never for a preview. */
  issuer: OriginIssuer | undefined;
  /** Whether this is the project's only origin. */
  last: boolean;
  onChanged: () => void;
}) {
  const [editOpen, setEditOpen] = useState(false);
  const [removeOpen, setRemoveOpen] = useState(false);
  const isPattern = origin.pattern.includes("*");

  return (
    // With an issuer line under it, the label sits on the URL's line.
    <DetailRow align={issuer ? "control" : "center"} label={KIND_LABEL[origin.kind]}>
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <div className="flex min-w-0 items-center justify-between gap-2">
          <div className="flex min-w-0 items-center gap-2">
            {isPattern ? (
              // The link's icon and gap as a spacer, so the text keeps the
              // linked rows' column.
              <span className="flex min-w-0 items-center gap-1 text-sm leading-5 text-foreground">
                <span aria-hidden className="size-3 shrink-0" />
                <span className="truncate">{origin.pattern}</span>
              </span>
            ) : (
              <OriginLink
                origin={origin.pattern}
                className="text-sm font-normal text-foreground"
                iconClassName="text-muted-foreground"
              />
            )}
            <CopyButton value={origin.pattern} label={`Copy ${origin.pattern}`} size="inline" />
          </div>
          <RowMenu name={origin.pattern} size="icon-xs" contentClassName="w-50">
            <DropdownMenuItem onSelect={() => setEditOpen(true)}>Edit</DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem variant="destructive" onSelect={() => setRemoveOpen(true)}>
              Remove
            </DropdownMenuItem>
          </RowMenu>
        </div>
        {issuer && <IssuerLine origin={origin.pattern} issuer={issuer} />}
      </div>
      <OriginDialog
        projectId={projectId}
        current={origin}
        issuer={issuer}
        open={editOpen}
        onOpenChange={setEditOpen}
        onChanged={onChanged}
      />
      <RemoveOriginDialog
        projectId={projectId}
        origin={origin}
        issuer={issuer}
        last={last}
        open={removeOpen}
        onOpenChange={setRemoveOpen}
        onRemoved={onChanged}
      />
    </DetailRow>
  );
}

/**
 * Add a pattern to the project, or with `current` change that one. No
 * description under the title: the two boxes say what each kind is
 * for.
 */
function OriginDialog({
  projectId,
  current,
  issuer,
  trigger,
  open,
  onOpenChange,
  onChanged,
}: {
  projectId: string;
  current?: Origin;
  issuer?: OriginIssuer;
  trigger?: ReactNode;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onChanged: () => void;
}) {
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      trigger={trigger}
      title={current ? "Edit origin" : "Add origin"}
    >
      <OriginForm
        projectId={projectId}
        current={current}
        issuer={issuer}
        onChanged={onChanged}
        onClose={() => onOpenChange(false)}
      />
    </FormDialog>
  );
}

/**
 * The origin form: the kind as two boxes, then the URL. With
 * `current` it edits that origin, otherwise it adds one. The kind decides
 * what the server accepts, so the field's placeholder and hint follow it.
 */
function OriginForm({
  projectId,
  current,
  issuer,
  onChanged,
  onClose,
}: {
  projectId: string;
  current?: Origin;
  /** What the origin being edited answers as an issuer now. */
  issuer?: OriginIssuer;
  /** Called once the project's origins changed, to reload them. */
  onChanged: () => void;
  onClose: () => void;
}) {
  const inputId = useId();
  const errorId = `${inputId}-error`;
  const hintId = `${inputId}-hint`;
  const [kind, setKind] = useState<OriginKind>(current?.kind ?? "primary");
  const [pattern, setPattern] = useState(current?.pattern ?? "");
  const next: Origin = { pattern: pattern.trim(), kind };
  const dirty = !current || next.pattern !== current.pattern || next.kind !== current.kind;
  // ADR 030: the refusal's own message is the human-facing string.
  const save = useSubmit(
    async () => {
      if (current) {
        await replaceOrigin(projectId, current, next, onChanged);
      } else {
        await api.addProjectOrigin(projectId, next);
      }
      toast.success(current ? "Origin edited" : "Origin added");
      onClose();
      onChanged();
    },
    current ? "The origin could not be changed." : "The origin could not be added.",
  );
  const { error } = save;

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void save.run();
  }

  return (
    // `contents`: the form is here for Enter-to-submit, the body and the
    // footer lay themselves out in the dialog's grid.
    <form className="contents" onSubmit={submit}>
      <div className={FORM_DIALOG_BODY}>
        <RadioGroup
          aria-label="Type"
          className="gap-2"
          value={kind}
          onValueChange={(value) => {
            setKind(value as OriginKind);
            save.clearError();
          }}
        >
          {KINDS.map((value) => (
            <RadioBox
              key={value}
              value={value}
              label={KIND_LABEL[value]}
              description={KIND_SUMMARY[value]}
              control="start"
            />
          ))}
        </RadioGroup>
        {/* A refusal makes the field invalid and takes the hint's place, and
          `aria-describedby` carries it: `Field` wires up no description of
          its own. */}
        <Field data-invalid={error ? true : undefined}>
          <FieldLabel htmlFor={inputId}>URL</FieldLabel>
          <Input
            id={inputId}
            name="pattern"
            required
            autoComplete="off"
            spellCheck={false}
            placeholder={KIND_PLACEHOLDER[kind]}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? errorId : hintId}
            value={pattern}
            onChange={(event) => {
              setPattern(event.target.value);
              // The message described the pattern that was refused; editing makes
              // it a different one.
              save.clearError();
            }}
          />
          {error ? (
            <FieldError id={errorId}>{error}</FieldError>
          ) : (
            <FieldDescription id={hintId}>{KIND_HINT[kind]}</FieldDescription>
          )}
        </Field>
        {issuer?.state === "on" && dirty && (
          <IssuerLossAlert
            issuer={issuer.issuer}
            reason={
              next.kind === "primary"
                ? "the new URL serves nothing until the next deploy."
                : "a preview origin is not an issuer."
            }
          />
        )}
      </div>

      <FormDialogFooter>
        <Button type="button" variant="outline" onClick={onClose} disabled={save.pending}>
          Cancel
        </Button>
        {/* Held while nothing would change, and while the server's refusal
            stands: the same request would be refused again. */}
        <Button
          type="submit"
          disabled={!dirty || next.pattern === "" || error !== undefined}
          loading={save.pending}
        >
          {current ? "Save" : "Add origin"}
        </Button>
      </FormDialogFooter>
    </form>
  );
}

/**
 * An edit is a remove and an add: the API keys origins by pattern and has no
 * update. The remove goes first. It is the more guarded of the two (an editor
 * may add but not remove), so a refusal there changes nothing, and the same
 * pattern cannot be held under two kinds. When the add is refused the
 * original is put back and the refusal shown, so the project ends as it
 * began; should that fail too, the page is reloaded and the message says
 * what is left. Between the two requests the origin is absent for a moment,
 * and a project whose only origin this is refuses it for that moment.
 */
async function replaceOrigin(
  projectId: string,
  current: Origin,
  next: Origin,
  onChanged: () => void,
): Promise<void> {
  await api.removeProjectOrigin(projectId, { pattern: current.pattern });
  try {
    await api.addProjectOrigin(projectId, next);
  } catch (refusal) {
    try {
      await api.addProjectOrigin(projectId, current);
    } catch (cause) {
      onChanged();
      throw new Error(
        `${current.pattern} was removed, but could not be put back. ${describeError(cause, "The request failed.")}`,
      );
    }
    throw refusal;
  }
}

/**
 * The remove confirmation. A primary origin's copy names the host whose
 * sign-ins stop; a preview pattern's says what can no longer register. The
 * project's only origin is different: without it the API admits only loopback
 * origins, so the copy says that.
 */
function RemoveOriginDialog({
  projectId,
  origin,
  issuer,
  last,
  open,
  onOpenChange,
  onRemoved,
}: {
  projectId: string;
  origin: Origin;
  issuer?: OriginIssuer;
  last: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onRemoved: () => void;
}) {
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title="Remove origin?"
      description={
        last
          ? "This is the project's only origin. Without it only a loopback origin is admitted, until the next one is added."
          : origin.kind === "primary"
            ? `Sign-ins from this URL are rejected right away. Users on ${hostOf(origin.pattern)} can no longer log in.`
            : `Preview deploys can no longer register URLs under ${origin.pattern}. Live previews are untouched.`
      }
      notice={
        issuer?.state === "on" && (
          <IssuerLossAlert
            className="mt-2"
            issuer={issuer.issuer}
            reason="a removed origin is not an issuer."
          />
        )
      }
      action="Remove origin"
      fallback="The origin could not be removed."
      onConfirm={async () => {
        await api.removeProjectOrigin(projectId, { pattern: origin.pattern });
        toast.success("Origin removed");
        onRemoved();
      }}
    />
  );
}

/** The host an exact origin names, or the origin itself when it does not parse. */
function hostOf(origin: string): string {
  try {
    return new URL(origin).host;
  } catch {
    return origin;
  }
}

/**
 * A primary origin's issuer under its URL, with a copy that shows on hover and
 * focus, and its metadata; or that the origin serves nothing until the next
 * deploy.
 */
function IssuerLine({ origin, issuer }: { origin: string; issuer: OriginIssuer }) {
  if (issuer.state === "not_deployed") {
    return <p className={DETAIL_VALUE_EMPTY}>Not served until the next deploy</p>;
  }
  return (
    <dl className="flex min-w-0 flex-col gap-1 text-sm leading-5">
      <dt className="font-medium text-muted-foreground">Issuer URL</dt>
      {/* The copy glyph sits 2px inside its 16px button, so it lands 6px after the URL. */}
      <dd className="group flex min-w-0 items-center gap-1">
        {/* One line, as the design draws it, cut in the middle: the tail, the
            project id, is what tells two projects' issuers apart. */}
        <IdText id={issuer.issuer} title={issuer.issuer} className="text-foreground" />
        <CopyButton
          value={issuer.issuer}
          label={`Copy ${issuer.issuer}`}
          size="inline"
          className={ROW_COPY}
        />
      </dd>
      <dt className="sr-only">Metadata</dt>
      <dd className="flex min-w-0">
        <Button asChild variant="link" size="xs" className="h-6 max-w-full px-0!">
          <a
            href={issuer.metadata}
            target="_blank"
            rel="noreferrer"
            aria-label={`OAuth metadata for ${origin}`}
          >
            <span className="truncate">OAuth metadata</span>
            <ExternalLink aria-hidden />
          </a>
        </Button>
      </dd>
    </dl>
  );
}
