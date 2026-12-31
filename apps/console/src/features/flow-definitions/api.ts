import { api } from "@/api/zitadel";
import type { FlowDefinitionEntry } from "./model";

/** Every login flow in the project, at its latest revision. */
export async function fetchAllFlows(projectId: string): Promise<FlowDefinitionEntry[]> {
  return api.listFlowDefinitions.all(projectId, { revisions: "latest", limit: 100 });
}
