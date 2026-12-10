"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";

import { config } from "@/config";
import { putNote, readNote, type SupportNote } from "@/lib/session";
import { handleRefundRequest, type SupportOutcome } from "@/lib/support-agent";
import { currentSession } from "@/lib/web-session";

const noteOf = (outcome: SupportOutcome): SupportNote => {
  switch (outcome.status) {
    case "refunded":
      return {
        status: "refunded",
        text: `Refunded $${outcome.refund.amount} (${outcome.refund.id}).`,
      };
    case "pending":
      return {
        status: "pending",
        text: "One of Shop's approvers must approve this refund first.",
        decisionId: outcome.decisionId,
        approvalUrl: outcome.approvalUrl,
      };
    case "denied":
      return {
        status: "denied",
        text: `Support cannot refund this order${outcome.reason ? ` (${outcome.reason})` : ""}.`,
        decisionId: outcome.decisionId,
      };
    case "refused":
      return { status: "refused", text: outcome.error };
  }
};

/** Ask the support agent to refund an order, or to try a pending one again. */
export async function askSupport(formData: FormData): Promise<void> {
  const session = await currentSession();
  if (session === undefined) {
    redirect("/signin");
  }
  const orderId = String(formData.get("order_id") ?? "");
  const previous = readNote(session.userId, orderId);
  const outcome = await handleRefundRequest(
    { config },
    {
      userAccessToken: session.accessToken,
      userId: session.userId,
      orderId,
      ...(previous?.status === "pending" && previous.decisionId
        ? { decisionId: previous.decisionId }
        : {}),
    },
  ).catch(
    (error: unknown): SupportOutcome => ({
      status: "refused",
      error: error instanceof Error ? error.message : String(error),
    }),
  );
  putNote(session.userId, orderId, noteOf(outcome));
  revalidatePath("/orders");
}
