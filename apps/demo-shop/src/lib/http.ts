import {
  ZitadelApprovalPending,
  type ZitadelCaller,
  ZitadelDenied,
  type ZitadelResource,
  ZitadelUnauthorized,
} from "@zitadel/sdk-resource";

import { RefundError } from "./store";

/**
 * Run a handler for a caller Zitadel vouches for, and answer every way it can
 * end in one shape: 401 with the metadata header, 403 for a missing scope or a
 * deny, 202 while a person must approve, 409 for an order that cannot be
 * refunded.
 */
export async function protectedRoute(
  zitadel: ZitadelResource,
  request: Request,
  scope: string,
  handle: (caller: ZitadelCaller) => Promise<Response>,
): Promise<Response> {
  let caller: ZitadelCaller;
  try {
    caller = await zitadel.verify(request);
  } catch (error) {
    if (error instanceof ZitadelUnauthorized) {
      return zitadel.unauthorized({ scope, error: "invalid_token" });
    }
    throw error;
  }
  if (!caller.scopes.includes(scope)) {
    return zitadel.unauthorized({ scope, error: "insufficient_scope" });
  }
  try {
    return await handle(caller);
  } catch (error) {
    if (error instanceof ZitadelApprovalPending) {
      return Response.json(
        { status: "pending", decision_id: error.decisionId, approval_url: error.url },
        { status: 202 },
      );
    }
    if (error instanceof ZitadelDenied) {
      return Response.json(
        { status: "denied", decision_id: error.decisionId, reason: error.reason, rule: error.rule },
        { status: 403 },
      );
    }
    if (error instanceof RefundError) {
      return Response.json({ status: "refused", error: error.message }, { status: 409 });
    }
    throw error;
  }
}
