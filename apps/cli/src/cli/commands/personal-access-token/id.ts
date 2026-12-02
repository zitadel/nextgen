import { z } from "zod";

import { RevokeMyPersonalAccessTokenParams } from "@/lib/backend/schemas";

/** A personal access token's id as the API spells one, `tkn_…`, trimmed as a prompt would take it. */
export const personalAccessTokenIdSchema = z
  .string()
  .trim()
  .pipe(RevokeMyPersonalAccessTokenParams.shape.personal_access_token_id);
