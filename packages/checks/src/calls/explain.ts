/**
 * What a walk over the sign-in calls came to when it did not let somebody in.
 * The counterpart of the table for a stored flow in `../explain.ts`: there is
 * no step to change, since the settings alone decide what the calls let
 * people do. So a fix names a setting.
 */
import { CHECKS_FILE } from "../configuration";
import type { WalkFailure, WalkRow } from "../explain";

const SIGN_UP_POLICY = ".zitadel/policies/sign_up.json";

const schema = ({ places }: WalkFailure): string => places.schema ?? "the user schema";
const slug = ({ provider }: WalkFailure): string => provider?.slug ?? "the provider";
const connection = ({ provider, places }: WalkFailure): string =>
  places.connections.get(provider?.slug ?? "") ?? `.zitadel/connections/${provider?.slug}.json`;
const refusedWith = ({ stuck }: WalkFailure, code: string): boolean =>
  stuck?.why === "refused" && stuck.error?.endsWith(`(${code})`) === true;

/** The shapes a walk over the sign-in calls fails in, most specific first. */
export const CALL_WALKS: readonly WalkRow[] = [
  {
    shape: "sign-up is closed",
    when: (failure) => failure.closed === "register",
    say: () => ({
      explanation: `${SIGN_UP_POLICY} sets "open" to false, so a new person cannot create an account.`,
      suggestedFix: `If sign-up is meant to be closed, accept this check by name and promise it in ${CHECKS_FILE}, so that it stays closed: { "name": "no-self-registration", "who": "new", "does": "sign_up", "ends": "refused" }. If it is not, set "open" to true.`,
    }),
  },
  {
    shape: "the walk broke",
    when: (failure) => failure.stopped === "broken",
    say: ({ failure }) => ({
      explanation: `The walk broke before it reached an answer (${failure}). That says nothing about the settings themselves.`,
      suggestedFix: "Run the checks again. If it breaks the same way, the server's log says why.",
    }),
  },
  {
    shape: "the provider is gone",
    when: (failure) => failure.stuck?.why === "provider" && failure.provider?.configured === false,
    say: (failure) => ({
      explanation: `This configuration has no ${slug(failure)} connection, so the sign-in does not offer it. Someone whose account came from ${slug(failure)} has nothing else to give.`,
      suggestedFix: `Keep ${connection(failure)} until these people have another way in.`,
    }),
  },
  {
    shape: "the server knows no providers",
    when: (failure) => failure.stuck?.why === "provider" && failure.stuck.error !== undefined,
    say: (failure) => ({
      explanation: `Nobody can sign in with ${slug(failure)} through the sign-in calls: ${failure.stuck?.error}.`,
      suggestedFix: "Update Zitadel to a version whose sign-in calls offer identity providers.",
    }),
  },
  {
    shape: "the provider is not offered",
    when: (failure) => failure.stuck?.why === "provider",
    say: (failure) => ({
      explanation: `The sign-in does not offer ${slug(failure)}, and someone who signs in with ${slug(failure)} has nothing else to give. The connection is there, and ${schema(failure)} does not turn it on.`,
      suggestedFix: `Add "${slug(failure)}" to "providers" of "x-auth-methods.sso" in ${schema(failure)}, with "enabled" set to true.`,
    }),
  },
  {
    shape: "the provider's user gets no account",
    when: (failure) => refusedWith(failure, "sign_in.no_account"),
    say: (failure) => ({
      explanation: `${slug(failure)} knows this person, and the project has no account for them and creates none. Either sign-up is closed ("open" in ${SIGN_UP_POLICY}), or the connection does not create users ("provisioning.creation" in ${connection(failure)}).`,
      suggestedFix: `If new people are not meant to come in this way, promise the refusal in ${CHECKS_FILE}. If they are, open the one that is closed.`,
    }),
  },
  {
    shape: "the schema refuses what the provider said",
    when: (failure) => refusedWith(failure, "sign_in.provider_data_rejected"),
    say: (failure) => ({
      explanation: `${schema(failure)} does not accept a value ${slug(failure)} verified. The person cannot change such a value, so no account can be made for them.`,
      suggestedFix: `Compare what "claim_mapping" in ${connection(failure)} fills with what ${schema(failure)} accepts there.`,
    }),
  },
  {
    shape: "the server refused them",
    when: (failure) => failure.stuck?.why === "refused",
    say: ({ stuck }) => ({
      explanation: `The server refused what the person did at "${stuck?.step}": ${stuck?.error ?? "it gave no reason"}`,
    }),
  },
  {
    shape: "the person has no password",
    when: (failure) => failure.stuck?.why === "nothing" && failure.stuck.lacks.includes("password"),
    say: (failure) => ({
      explanation: `The sign-in takes only a password at "${failure.stuck?.step}", which this person does not have.`,
      suggestedFix: `Keep "passkey" enabled under "x-auth-methods" in ${schema(failure)} while people hold only a passkey.`,
    }),
  },
  {
    shape: "the person has no passkey",
    when: (failure) => failure.stuck?.why === "nothing" && failure.stuck.lacks.includes("passkey"),
    say: (failure) => ({
      explanation: `The sign-in takes only a passkey at "${failure.stuck?.step}", which this person does not have.`,
      suggestedFix: `Keep "password" enabled under "x-auth-methods" in ${schema(failure)} while people hold only a password.`,
    }),
  },
  {
    shape: "the settings turn every way in off",
    when: (failure) => failure.stuck?.why === "nothing",
    say: (failure) => ({
      explanation: `Nothing this person can do is offered at "${failure.stuck?.step}".`,
      suggestedFix: `Look at what "x-auth-methods" in ${schema(failure)} turns on.`,
    }),
  },
];
