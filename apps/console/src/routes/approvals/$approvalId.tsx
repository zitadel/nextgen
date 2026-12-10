import { createFileRoute } from "@tanstack/react-router";

import {
  ApproverSignInNeeded,
  getApproval,
  getApprovalSignIn,
  hasApproverToken,
  startSignIn,
} from "@/features/approvals/api";
import {
  ApprovalPage,
  type ApprovalPageState,
} from "@/features/approvals/components/approval-page";
import { describeError } from "@/lib/api-error";

/**
 * The approval page (agent-authority.md §4): a decision's `approval.url`.
 *
 * A top-level route outside `_authed`: the approver is a person of the
 * approval's project, signed in on that project's issuer, not a console
 * operator. The loader asks the server where to sign them in, which also
 * says whether anything still waits; with a token from the callback it reads
 * the approval itself.
 */
export const Route = createFileRoute("/approvals/$approvalId")({
  staticData: { view: "details" },
  loader: async ({ params }): Promise<ApprovalPageState> => {
    try {
      const signIn = await getApprovalSignIn(params.approvalId);
      if (!signIn) return { kind: "closed" };
      if (!hasApproverToken(params.approvalId)) return { kind: "sign_in" };
      return { kind: "open", approval: await getApproval(params.approvalId) };
    } catch (cause) {
      if (cause instanceof ApproverSignInNeeded) return { kind: "sign_in", reason: cause.message };
      return {
        kind: "error",
        message: describeError(cause, "The approval could not be loaded. Try again."),
      };
    }
  },
  // The answer the page reaches must not be replaced by a re-read.
  shouldReload: false,
  component: ApprovalScreen,
});

function ApprovalScreen() {
  const state = Route.useLoaderData();
  const { approvalId } = Route.useParams();
  const signIn = async () => {
    const where = await getApprovalSignIn(approvalId);
    if (!where) throw new Error("This request is no longer open.");
    await startSignIn(approvalId, where);
  };
  return <ApprovalPage key={state.kind} approvalId={approvalId} state={state} onSignIn={signIn} />;
}
