import { useState } from "react";

import { FormError } from "@/components/form-error";
import {
  StandaloneCard,
  StandaloneScreen,
  StandaloneStatusCard,
} from "@/components/standalone-screen";
import { SECTION_HEADING } from "@/components/typography";
import { Button } from "@/components/ui/button";
import { useSubmit } from "@/hooks/use-submit";

import { ApproverSignInNeeded, answerApproval } from "../api";
import { type Approval, describeCaller, describeContext } from "../model";

const BODY = "text-muted-foreground text-sm leading-5";

/** What the page shows for an approval: every state has one card. */
export type ApprovalPageState =
  /** Unknown, or no longer pending: the server says which to nobody. */
  | { kind: "closed" }
  /** The approver must sign in (again) before the approval can be read. */
  | { kind: "sign_in"; reason?: string }
  /** The signed-in person may read it. */
  | { kind: "open"; approval: Approval }
  | { kind: "error"; message: string };

/**
 * The approval page (agent-authority.md §4): what an agent asks to do, who
 * asked and which rule asked a person, with **Approve** and **Decline**.
 * The approver signs in afresh on the approval's issuer; a step-up refusal
 * asks them to sign in again.
 */
export function ApprovalPage({
  approvalId,
  state,
  onSignIn,
}: {
  approvalId: string;
  state: ApprovalPageState;
  /** Starts a fresh sign-in at the approval's issuer and leaves the page. */
  onSignIn: () => Promise<void>;
}) {
  return (
    <StandaloneScreen heading="Approval">
      <ApprovalCard approvalId={approvalId} state={state} onSignIn={onSignIn} />
    </StandaloneScreen>
  );
}

function ApprovalCard({
  approvalId,
  state,
  onSignIn,
}: {
  approvalId: string;
  state: ApprovalPageState;
  onSignIn: () => Promise<void>;
}) {
  const [current, setCurrent] = useState(state);
  const signIn = useSubmit(onSignIn, "Could not start the sign-in. Try again.");

  if (current.kind === "closed") {
    return (
      <StandaloneStatusCard title="Approval unavailable">
        <p className={BODY}>
          This request was already answered, ran out, or never existed. Nothing waits for you here.
        </p>
      </StandaloneStatusCard>
    );
  }
  if (current.kind === "error") {
    return (
      <StandaloneStatusCard title="Approval could not be loaded">
        <FormError message={current.message} />
      </StandaloneStatusCard>
    );
  }
  if (current.kind === "sign_in") {
    return (
      <StandaloneStatusCard title="An agent asks for your approval">
        <p className={BODY}>
          {current.reason ??
            "Sign in with a passkey or your company's sign-in to see what it asks. You answer within five minutes of signing in."}
        </p>
        <FormError message={signIn.error} />
        <Button
          className="w-full px-2.5"
          loading={signIn.pending}
          onClick={() => void signIn.run()}
        >
          Sign in to review
        </Button>
      </StandaloneStatusCard>
    );
  }
  return (
    <OpenApproval
      approvalId={approvalId}
      approval={current.approval}
      onSignInAgain={(reason) => setCurrent({ kind: "sign_in", reason })}
    />
  );
}

function OpenApproval({
  approvalId,
  approval: initial,
  onSignInAgain,
}: {
  approvalId: string;
  approval: Approval;
  onSignInAgain: (reason: string) => void;
}) {
  const [approval, setApproval] = useState(initial);
  const [answered, setAnswered] = useState(false);
  const answer = (choice: "approve" | "decline") => async () => {
    try {
      setApproval(await answerApproval(approvalId, choice));
      setAnswered(true);
    } catch (cause) {
      if (cause instanceof ApproverSignInNeeded) {
        onSignInAgain(cause.message);
        return;
      }
      throw cause;
    }
  };
  const approve = useSubmit(answer("approve"), "Could not approve. Try again.");
  const decline = useSubmit(answer("decline"), "Could not decline. Try again.");
  const busy = approve.pending || decline.pending;
  const pending = approval.status === "pending";

  return (
    <StandaloneCard gap="gap-5">
      <div className="flex flex-col gap-2">
        <h1 className={`${SECTION_HEADING} wrap-anywhere`}>
          {pending ? "Approve this action?" : outcomeTitle(approval.status)}
        </h1>
        <p className={`${BODY} wrap-anywhere`}>
          <span className="text-foreground font-mono">{approval.action}</span> on {approval.api}
        </p>
      </div>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
        {describeContext(approval.context).map(([key, value]) => (
          <Row key={key} label={key} value={value} />
        ))}
        {approval.resource && <Row label="resource" value={approval.resource} />}
        <Row label="asked by" value={describeCaller(approval.caller).join(" ")} />
        {approval.rule && <Row label="rule" value={approval.rule} />}
        <Row label="approvals" value={`${approval.given} of ${approval.required}`} />
        {pending && (
          <Row label="open until" value={new Date(approval.expires_at).toLocaleString()} />
        )}
      </dl>
      <FormError message={approve.error ?? decline.error} />
      {pending && answered && (
        <p className={BODY}>Your approval is recorded. The agent waits for the others.</p>
      )}
      {pending && !answered && (
        <div className="flex flex-col items-center gap-2">
          <Button
            className="w-full px-2.5"
            loading={approve.pending}
            disabled={busy}
            onClick={() => void approve.run()}
          >
            Approve
          </Button>
          <Button
            variant="link"
            className="text-muted-foreground px-2.5"
            loading={decline.pending}
            disabled={busy}
            onClick={() => void decline.run()}
          >
            Decline
          </Button>
        </div>
      )}
    </StandaloneCard>
  );
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <>
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="text-foreground wrap-anywhere font-mono">{value}</dd>
    </>
  );
}

function outcomeTitle(status: Approval["status"]): string {
  switch (status) {
    case "granted":
      return "Approved: the agent may go ahead once";
    case "declined":
      return "Declined: the agent may not do this";
    case "expired":
      return "This request ran out";
    default:
      return "Approval";
  }
}
