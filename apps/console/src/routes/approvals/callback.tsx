import { createFileRoute, redirect } from "@tanstack/react-router";

import { finishSignIn } from "@/features/approvals/api";
import { ApprovalPage } from "@/features/approvals/components/approval-page";
import { describeError } from "@/lib/api-error";

type CallbackSearch = { code?: string; state?: string; error?: string };

/**
 * Where the approval's issuer sends the approver back
 * (`<console>/approvals/callback`, the redirect URI of the approval page's
 * built-in client). It redeems the code and returns to the approval.
 */
export const Route = createFileRoute("/approvals/callback")({
  staticData: { view: "none" },
  validateSearch: (search: Record<string, unknown>): CallbackSearch => ({
    code: typeof search.code === "string" ? search.code : undefined,
    state: typeof search.state === "string" ? search.state : undefined,
    error: typeof search.error === "string" ? search.error : undefined,
  }),
  loaderDeps: ({ search }) => search,
  loader: async ({ deps }) => {
    let approvalId: string;
    try {
      approvalId = await finishSignIn(deps);
    } catch (cause) {
      return {
        message: describeError(cause, "The sign-in did not finish. Open the approval link again."),
      };
    }
    throw redirect({ to: "/approvals/$approvalId", params: { approvalId }, replace: true });
  },
  shouldReload: false,
  component: CallbackScreen,
});

function CallbackScreen() {
  const { message } = Route.useLoaderData();
  return (
    <ApprovalPage
      approvalId=""
      state={{ kind: "error", message }}
      onSignIn={async () => undefined}
    />
  );
}
