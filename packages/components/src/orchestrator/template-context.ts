/**
 * Liquid template context contract.
 *
 * The orchestrator feeds tenant Liquid templates a stable, renderer-friendly
 * projection of the wire `CreateFlow201` shape. Capability arrays
 * (`fields`, `actions`) and the gates object are typed straight from
 * the orval-generated wire so templates iterate over the same schema the
 * server promises.
 *
 * The orchestrator owns these projections that don't exist on the wire:
 *
 * 1. `errors` — lifted from `step.error: string | null` so templates iterate
 *    uniformly even though the wire only carries one error string.
 * 2. `messages` — populated by orchestrator decoration hooks (info banners,
 *    sticky notices); not on the wire.
 * 3. `identity` — resolved client-side for greet-by-name; not on the wire.
 * 4. `pending_action` — the action a submit in flight was sent with, so only
 *    the control that started it shows progress; not on the wire.
 */
import type {
  CreateFlow201Client,
  CreateFlow201Step,
  CreateFlow201StepActionsItem,
  CreateFlow201StepChallenge,
  CreateFlow201StepConsent,
  CreateFlow201StepFieldsItem,
  CreateFlow201StepGates,
  CreateFlow201StepIdentifier,
  CreateFlow201StepSsoProvidersItem,
} from "@zitadel/api/generated/model";

import type { Branding } from "./branding.js";

export type FlowMessage = {
  level: "info" | "warning";
  text_key: string;
};

export type FlowError = {
  code?: string;
  text_key?: string;
  message?: string;
  /**
   * Supplementary free text shown below the localized body — the provider's
   * own `error_description` on a failed external sign-in, which the catalog
   * cannot localize because it is the vendor's words, not ours.
   */
  detail?: string;
  /** A link about the error (the provider's `error_uri`), rendered when set. */
  uri?: string;
  /**
   * Name of the step field this error targets. When set (and the step renders
   * that field), the template routes the error inline under the control via
   * the `fieldError` filter; when absent it renders in the form-level banner
   * (`formLevelError`). See `localiseFlowErrorKeys` in `liquid.ts`.
   */
  field?: string;
};

export type FlowIdentity = {
  display_name?: string;
  email_address?: string;
  avatar_url?: string;
};

/**
 * Liquid render context. The orchestrator builds this from the wire
 * `CreateFlow201` payload before invoking the engine.
 *
 * Capability dictionaries point at the orval wire shapes directly. The only
 * client-only pieces are `messages`, `identity`, `errors`, the resolved
 * `branding` (v2 superset), `loading` and `pending_action`.
 */
export type LiquidContext = {
  step: Pick<CreateFlow201Step, "name" | "complete" | "texts">;
  fields: readonly CreateFlow201StepFieldsItem[];
  actions: readonly CreateFlow201StepActionsItem[];
  gates: CreateFlow201StepGates;
  sso_providers: readonly CreateFlow201StepSsoProvidersItem[];
  challenge: CreateFlow201StepChallenge | null;
  /**
   * The account the step signs in to, when the visitor named it on an
   * earlier step (`step.identifier`); the template shows it with a way to
   * change it.
   */
  identifier: CreateFlow201StepIdentifier | null;
  /**
   * What the visitor is asked to agree to, on the `consent` step the server
   * inserts before it answers an OAuth client that is not the project's own
   * (`step.consent`): who asks, where the answer goes, and what for.
   */
  consent: CreateFlow201StepConsent | null;
  /**
   * The OAuth client whose authorization request the flow answers
   * (`FlowResponse.client`), on every step of such a flow: the application
   * the visitor signs in to. `null` in a flow that answers none. The name is
   * the client's own text, and a first-party client is the only one the
   * project vouches for.
   */
  client: CreateFlow201Client | null;
  messages: readonly FlowMessage[];
  identity: FlowIdentity | null;
  errors: readonly FlowError[];
  branding: Branding | Record<string, never>;
  loading: boolean;
  /**
   * The action of the submit in flight, or `null` when the busy state has no
   * single control behind it (a preview of `loading`). Only that control shows
   * progress.
   */
  pending_action: string | null;
};
