import type { ZitadelApi } from "@zitadel/api/client";

import type { DevInboxCodeOptions } from "./types";

const POLL_INTERVAL_MS = 200;

/**
 * The newest code the project's dev inbox holds for `to`, polling until one
 * arrives: a reset code is mailed after the step answers, so the message can
 * trail the page that asks for it.
 */
export async function devInboxCode(
  api: ZitadelApi,
  projectId: string,
  to: string,
  { template, after, timeoutMs = 10_000 }: DevInboxCodeOptions = {},
): Promise<string> {
  const deadline = Date.now() + timeoutMs;
  const address = to.toLowerCase();
  for (;;) {
    const { messages } = await api.listDevMessages({ project_id: projectId, limit: 100 });
    // Newest first, as the endpoint lists them.
    const found = messages.find(
      (message) =>
        message.to.toLowerCase() === address &&
        message.code !== undefined &&
        (template === undefined || message.template === template) &&
        (after === undefined || new Date(message.created_at) >= after),
    );
    if (found?.code) return found.code;
    if (Date.now() >= deadline) {
      throw new Error(
        `no code for ${to} in the dev inbox of project ${projectId} after ${timeoutMs} ms`,
      );
    }
    await new Promise((resolve) => setTimeout(resolve, POLL_INTERVAL_MS));
  }
}
