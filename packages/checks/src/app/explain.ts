/**
 * What a walk through an app's own pages came to when it did not let somebody
 * in, in words the app's developer can act on. The counterpart of the table
 * for a stored flow in `../explain.ts`: what is wrong is on a page of the app,
 * so that is where a fix points, and not at a file of a flow.
 */
import { CHECKS_FILE } from "../configuration";
import type { WalkFailure, WalkRow } from "../explain";

const page = ({ stuck }: WalkFailure): string => `Page "${stuck?.step}"`;
const signIn = ({ places }: WalkFailure): string => `"${places.app?.sign_in ?? "/"}"`;
const account = ({ places }: WalkFailure): string => `"${places.app?.account ?? "/"}"`;

/** The shapes a walk through an app fails in, most specific first. */
export const PAGE_WALKS: readonly WalkRow[] = [
  {
    shape: "the app has no sign-up page",
    when: (failure) => failure.closed === "register",
    say: () => ({
      explanation: `"app" in ${CHECKS_FILE} names no "sign_up" page, so a new person has nowhere to create an account.`,
      suggestedFix: `If the app has such a page, name it as "sign_up". If sign-up is meant to be closed, accept this check by name and promise it in ${CHECKS_FILE}, so that it stays closed: { "name": "no-self-registration", "who": "new", "does": "sign_up", "ends": "refused" }.`,
    }),
  },
  {
    shape: "the app crashed",
    when: (failure) => failure.stuck?.why === "crashed",
    say: (failure) => ({
      explanation: `The app failed on its own side: ${failure.failure}. Whoever comes this way does not get in.`,
      suggestedFix:
        "Fix what the app's own output names. It fails on this configuration, so start the app against a local project with the same .zitadel/ to see it.",
    }),
  },
  {
    shape: "the walk broke",
    when: (failure) => failure.stopped === "broken",
    say: ({ failure }) => ({
      explanation: `The walk broke before it reached an answer (${failure}). That says nothing about the login itself.`,
      suggestedFix:
        "Run the checks again. If it breaks the same way, open the page by hand and look at what is in the way.",
    }),
  },
  {
    shape: "the app lets them in without a session",
    when: (failure) => failure.stuck?.why === "outside",
    say: (failure) => ({
      explanation: `${account(failure)} shows this person as signed in, and Zitadel has no session for them. The app decided that by itself, so nothing the configuration requires was asked of them.`,
      suggestedFix:
        "Have the app sign people in only with a session Zitadel gave it, and check that session on every page that needs one.",
    }),
  },
  {
    shape: "the app lost the session",
    when: (failure) => failure.stuck?.why === "lost",
    say: (failure) => ({
      explanation: `Zitadel signed this person in, and ${account(failure)} does not show their email address. Either the app did not keep the session, or that page does not name the person.`,
      suggestedFix: `Have the app keep the session Zitadel gives it, for example in a cookie. If ${account(failure)} is the wrong page to look at, name one that shows the signed-in person's email address as "account" under "app" in ${CHECKS_FILE}.`,
    }),
  },
  {
    shape: "got in without the provider",
    when: (failure) => failure.signedIn && failure.provider !== undefined,
    say: (failure) => ({
      explanation: `No page on the way offered ${failure.provider?.slug}, and the app let the person in without it. Whoever comes to sign in with ${failure.provider?.slug} never sees it.`,
      suggestedFix: `Put a button for ${failure.provider?.slug} on ${signIn(failure)}.`,
    }),
  },
  {
    shape: "the provider is gone",
    when: (failure) => failure.stuck?.why === "provider" && failure.provider?.configured === false,
    say: ({ provider, stuck, places }) => ({
      explanation: `This configuration has no ${provider?.slug} connection, so the app cannot offer it. Someone whose account came from ${provider?.slug} has nothing to give when page "${stuck?.step}" asks for a password or a passkey.`,
      suggestedFix: `Keep ${
        places.connections.get(provider?.slug ?? "") ??
        `.zitadel/connections/${provider?.slug}.json`
      } until these people have another way in.`,
    }),
  },
  {
    shape: "the provider is not offered",
    when: (failure) => failure.stuck?.why === "provider",
    say: (failure) => ({
      explanation: `No page offers ${failure.provider?.slug} before page "${failure.stuck?.step}" asks for a password or a passkey. Someone who signs in with ${failure.provider?.slug} has none to give.`,
      suggestedFix: `Put a button for ${failure.provider?.slug} on ${signIn(failure)}. The checks know it by the connection's name on it.`,
    }),
  },
  {
    shape: "a page wants a passkey they cannot create",
    when: (failure) =>
      failure.stuck?.why === "refused" &&
      failure.stuck.lacks.includes("passkey") &&
      !failure.stuck.offers.some(({ kind }) => kind === "passkey_register"),
    say: (failure) => ({
      explanation: `${page(failure)} asks for a passkey. This person has none, the page offers no way to create one, and it did not let them on without it. It said: ${failure.stuck?.error ?? "nothing"}`,
      suggestedFix: "Offer to create a passkey on that page.",
    }),
  },
  {
    shape: "the page turned them away",
    when: (failure) => failure.stuck?.why === "refused",
    say: (failure) => ({
      explanation: `${page(failure)} did not let this person on. It said: ${failure.stuck?.error ?? "nothing"}`,
    }),
  },
  {
    shape: "the page did not react",
    when: (failure) => failure.stuck?.why === "unmoved",
    say: (failure) => ({
      explanation: `${page(failure)} did not react to what the person did: it stayed as it was and gave no reason (${failure.failure}).`,
      suggestedFix:
        "If the login refused them, have the page say so. If it did not, its button does nothing.",
    }),
  },
  {
    shape: "the pages go round in circles",
    when: (failure) => failure.stuck?.why === "circles",
    say: (failure) => ({
      explanation: `The app sends this person round in circles: ${failure.failure}.`,
      suggestedFix: `Look at where the app sends someone after that page. It has to end on a session, or say why not.`,
    }),
  },
  {
    shape: "a page asks for a password the person does not have",
    when: (failure) => failure.stuck?.why === "nothing" && failure.stuck.lacks.includes("password"),
    say: (failure) => ({
      explanation: `${page(failure)} asks for a password, which this person does not have, and offers nothing else they could use.`,
      suggestedFix: "Offer the passkey on that page, or on one before it.",
    }),
  },
  {
    shape: "a page takes only a passkey the person does not have",
    when: (failure) => failure.stuck?.why === "nothing" && failure.stuck.lacks.includes("passkey"),
    say: (failure) => ({
      explanation: `${page(failure)} takes only a passkey, which this person does not have, and offers no way to create one or to go on without it.`,
      suggestedFix: "Offer to create a passkey on that page.",
    }),
  },
  {
    shape: "a page leads nowhere",
    when: (failure) => failure.stuck?.why === "nothing",
    say: (failure) => ({
      explanation: `The way in ended on page "${failure.stuck?.step}": the person is not signed in, and nothing on it takes them further.`,
      suggestedFix:
        "Send people on from that page, or say on it what they have to do. The checks go by the words on buttons and labels, in English.",
    }),
  },
];
