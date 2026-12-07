import { Layers3 } from "lucide-react";
import { type ReactNode, useEffect, useId, useState } from "react";
import { toast } from "sonner";

import { DeploymentStatusBadge } from "./deployment-status-badge";
import {
  FormSheet,
  FormSheetForm,
  SHEET_LABEL_ROW,
  SHEET_LEGEND,
  SHEET_SECTION,
} from "@/components/form-sheet";
import { RadioBox } from "@/components/radio-box";
import { OriginLink } from "@/components/origin-link";
import { Badge } from "@/components/ui/badge";
import { Field, FieldLabel, FieldLegend, FieldSet } from "@/components/ui/field";
import { FieldOptionalIndicator } from "@/components/ui/field-optional-indicator";
import { RadioGroup } from "@/components/ui/radio-group";
import { Separator } from "@/components/ui/separator";
import { Textarea } from "@/components/ui/textarea";
import { useSubmit } from "@/hooks/use-submit";
import { describeError } from "@/lib/api-error";
import { formatDateTime } from "@/lib/date";
import {
  type Deployment,
  KIND_LABEL,
  droppedOrigins,
  type RollbackTargets,
  listRollbackTargets,
  returningOrigins,
  rollbackDeployment,
} from "@/features/deployments/deployment";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import {
  deploymentOAuth,
  hasOriginIssuers,
  lostIssuers,
  type OAuthState,
  servedIssuers,
} from "@/features/deployments/oauth";
import { OriginLossAlert } from "./issuer-loss-alert";
import { OAuthStatusRow } from "./oauth-status";

/** The live deployment, as a card that is not a choice: the chosen card's face. */
const SUMMARY_CARD =
  "flex flex-col gap-3 rounded-md border border-input bg-primary/5 p-[11px] dark:bg-primary/10";

/** What a rolled-back deployment says. */
export const ROLLED_BACK_MESSAGE = "Deployment rolled back";

/**
 * The Roll back deployment drawer: what the primary origins serve now, the
 * superseded deployments they can go back to, and an optional message.
 *
 * The rollback is a new deployment of the chosen deployment's release, with
 * the one rolled back to on its record. The live deployment is sent along as
 * the one the operator saw, so a deployment that landed meanwhile refuses
 * the rollback instead of being rolled over.
 *
 * Once a deployment is chosen a row under the choices says whether its
 * release has OAuth enabled, and a warning names each origin that is an issuer
 * now and stops being one: the restored release has OAuth disabled, or the
 * restored deployment left the origin out. The rollback waits for both reads,
 * so the warning is never skipped.
 *
 * `deploymentId` preselects a choice, from a row or a release that named
 * it. Controlled by the caller when opened from a menu.
 */
export function RollbackSheet({
  children,
  deploymentId,
  open,
  onOpenChange,
  onRolledBack,
}: {
  /** The trigger, for callers that have one. */
  children?: ReactNode;
  /** The deployment to offer as chosen. */
  deploymentId?: string;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** Called once the rollback is recorded, so the caller refreshes what it shows. */
  onRolledBack: () => void | Promise<void>;
}) {
  return (
    <FormSheet trigger={children} open={open} onOpenChange={onOpenChange}>
      {(close) => (
        <RollbackForm deploymentId={deploymentId} onRolledBack={onRolledBack} onClose={close} />
      )}
    </FormSheet>
  );
}

function RollbackForm({
  deploymentId,
  onRolledBack,
  onClose,
}: {
  deploymentId?: string;
  onRolledBack: () => void | Promise<void>;
  onClose: () => void;
}) {
  const projectId = useRequiredProjectScope();
  const messageId = useId();
  const [targets, setTargets] = useState<RollbackTargets | undefined>(undefined);
  const [selected, setSelected] = useState(deploymentId ?? "");
  const [message, setMessage] = useState("");
  const [loadError, setLoadError] = useState<string | undefined>(undefined);
  // Each read deployment's OAuth state, by id: the live one and the chosen one.
  const [oauth, setOAuth] = useState<Record<string, OAuthState>>({});

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      try {
        const loaded = await listRollbackTargets(projectId);
        if (cancelled) return;
        setTargets(loaded);
        // A preselection the drawer cannot offer, such as the live deployment
        // itself, is dropped rather than submitted unseen.
        if (deploymentId && !loaded.options.some((option) => option.id === deploymentId)) {
          setSelected("");
        }
      } catch (cause) {
        if (!cancelled) setLoadError(describeError(cause, "Could not load the deployments."));
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [projectId, deploymentId]);

  const restored = targets?.options.find((option) => option.id === selected);
  const current = targets?.current;
  useOAuthOf(current, setOAuth);
  useOAuthOf(restored, setOAuth);

  // History keeps every origin a deployment froze; one removed since, or no
  // longer primary, is no issuer now.
  const served = servedIssuers(current, current && oauth[current.id]);
  // The restored release's state, once the live one's is read too: until then
  // it is not known which issuers the rollback ends.
  const checked =
    restored && (current === undefined || oauth[current.id] !== undefined)
      ? oauth[restored.id]
      : undefined;
  const lost =
    restored && targets && hasOriginIssuers(projectId)
      ? lostIssuers(
          served && {
            ...served,
            origins: served.origins.filter((origin) => targets.primaryOrigins.includes(origin)),
          },
          servedIssuers(restored, oauth[restored.id]),
        )
      : [];
  // The warning says what a dropped origin refuses, so the note leaves out
  // the ones it names.
  const dropped =
    restored && targets
      ? droppedOrigins(restored, targets.primaryOrigins).filter(
          (origin) => !lost.some((entry) => entry.origin === origin),
        )
      : [];
  const returning =
    restored && targets ? returningOrigins(restored, targets.current, targets.primaryOrigins) : [];

  const rollback = useSubmit(async () => {
    await rollbackDeployment(projectId, selected, {
      message: message.trim() || undefined,
      expectedDeploymentId: targets?.current?.id,
    });
    toast.success(ROLLED_BACK_MESSAGE);
    onClose();
    await onRolledBack();
  }, "The deployment could not be rolled back.");

  return (
    <FormSheetForm
      title="Roll back deployment"
      submitLabel="Roll back deployment"
      canSubmit={checked !== undefined}
      pending={rollback.pending}
      error={rollback.error ?? loadError}
      onSubmit={() => void rollback.run()}
      onClose={onClose}
    >
      <div className={SHEET_SECTION}>
        <div className="flex flex-col gap-3">
          <h3 className={SHEET_LEGEND}>Current deployment</h3>
          {targets === undefined ? (
            <p className="text-xs leading-4 text-muted-foreground">Loading deployments…</p>
          ) : targets.current === undefined ? (
            <p className="text-xs leading-4 text-muted-foreground">
              No deployment is live on the primary origins.
            </p>
          ) : (
            <div className={SUMMARY_CARD}>
              <div className="flex items-center gap-1">
                <span className="text-sm leading-none font-medium text-foreground">
                  {KIND_LABEL[targets.current.kind]}
                </span>
                <DeploymentStatusBadge status={targets.current.status} />
              </div>
              <DeploymentFacts deployment={targets.current} />
            </div>
          )}
        </div>

        <Separator />

        <FieldSet>
          <FieldLegend variant="label" className={SHEET_LEGEND}>
            Roll back to
          </FieldLegend>
          {targets !== undefined && targets.options.length === 0 ? (
            <p className="text-xs leading-4 text-muted-foreground">
              There is no earlier deployment to roll back to.
            </p>
          ) : (
            <RadioGroup value={selected} onValueChange={setSelected} aria-label="Roll back to">
              {targets?.options.map((option) => (
                <RollbackOption key={option.id} deployment={option} />
              ))}
            </RadioGroup>
          )}
          {restored && <OAuthStatusRow state={checked} />}
          {dropped.length > 0 && (
            <p className="text-xs leading-4 text-muted-foreground">
              {dropped.join(", ")} {dropped.length === 1 ? "is" : "are"} not part of the restored
              deployment and will refuse sign-in until the next deploy.
            </p>
          )}
          {returning.length > 0 && (
            <p className="text-xs leading-4 text-muted-foreground">
              {returning.join(", ")} will serve this release again.
            </p>
          )}
          <OriginLossAlert lost={lost} off="The restored release has OAuth disabled." />
        </FieldSet>

        <Separator />

        <Field>
          <div className={SHEET_LABEL_ROW}>
            <FieldLabel htmlFor={messageId}>Message</FieldLabel>
            <FieldOptionalIndicator />
          </div>
          <Textarea
            id={messageId}
            name="message"
            maxLength={1024}
            placeholder="Describe the reason for this rollback"
            value={message}
            onChange={(event) => setMessage(event.target.value)}
          />
        </Field>
      </div>
    </FormSheetForm>
  );
}

/** Reads the deployment's OAuth state into `known` once it is in hand. */
function useOAuthOf(
  deployment: Deployment | undefined,
  setKnown: (update: (known: Record<string, OAuthState>) => Record<string, OAuthState>) => void,
) {
  useEffect(() => {
    if (deployment === undefined) return;
    let cancelled = false;
    void deploymentOAuth(deployment).then((state) => {
      if (!cancelled) setKnown((known) => ({ ...known, [deployment.id]: state }));
    });
    return () => {
      cancelled = true;
    };
  }, [deployment, setKnown]);
}

/**
 * A superseded deployment as a choice. Named by what tells two choices apart,
 * which is not its id.
 */
function RollbackOption({ deployment }: { deployment: Deployment }) {
  const deployedAt = formatDateTime(deployment.deployed_at);
  return (
    <RadioBox
      value={deployment.id}
      label={KIND_LABEL[deployment.kind]}
      name={`${deployment.release_id}, deployed ${deployedAt}`}
      // Every choice is a primary deployment another one replaced.
      badge={<Badge variant="secondary">Superseded</Badge>}
      description={<time dateTime={deployment.deployed_at}>{deployedAt}</time>}
      details={<DeploymentFacts deployment={deployment} />}
    />
  );
}

/** The release, then each origin as a link. */
function DeploymentFacts({ deployment }: { deployment: Deployment }) {
  return (
    <ul className="flex flex-col gap-1">
      <li className="flex min-w-0">
        <span className="flex h-6 min-w-0 items-center gap-1 text-xs font-medium text-muted-foreground">
          <Layers3 aria-hidden className="size-3 shrink-0" />
          <span className="truncate">{deployment.release_id}</span>
        </span>
      </li>
      {deployment.targets.map((target) => (
        <li key={target.origin} className="flex min-w-0">
          <OriginLink origin={target.origin} className="text-muted-foreground" />
        </li>
      ))}
    </ul>
  );
}
