import { MapBox, type MapPart, SolutionPage, solutionMetadata } from "../../solution-page";

export const metadata = solutionMetadata("b2c");

// The account's life, in six stages. What ships and what's planned:
// - ships: sign-up in your app with your own fields, bots stopped by a proof
//   of work and a rate limit before an account exists (User management's
//   and Embedded login's recorded runs; packages/config/defaults/
//   README-policies.md); sign-in with a passkey first, or Google or any
//   OpenID Connect provider (Sign-in methods' and Social login's runs).
// - planned: password recovery (choose-version/features.ts' roadmap);
//   people managing their own profile, passkeys and password, seeing their
//   own activity, and completing their profile later, each on the
//   founder's word (2026-11-30). Each planned sentence says what exists
//   today: a new password set through the API, the session card with
//   sign-out, events for the people who run the project, and the form at a
//   first social sign-in asking only for what the provider didn't send.
const PARTS: readonly MapPart[] = [
  {
    n: 1,
    name: "Sign up",
    sentence:
      "People sign up in your app with the fields your user schema asks for, and a proof of work and a rate limit stop bots before an account exists.",
    feature: "user-management",
  },
  {
    n: 2,
    name: "Sign in",
    sentence: "They sign in with a passkey first, or with Google or any OpenID Connect provider.",
    feature: "sign-in-methods",
  },
  {
    n: 3,
    name: "Recover",
    sentence:
      "A forgotten password gets reset by the person; today you set a new one for them through the API.",
    feature: "sign-in-methods",
    planned: true,
  },
  {
    n: 4,
    name: "Manage",
    sentence:
      "People change their own profile, passkeys and password; today the only signed-in screen is a session card that signs them out.",
    feature: "embedded-login",
    planned: true,
  },
  {
    n: 5,
    name: "See activity",
    sentence:
      "People see their own sign-ins and changes; today events are for the people who run your project.",
    feature: "events",
    planned: true,
  },
  {
    n: 6,
    name: "Complete the profile later",
    sentence:
      "Your app asks for more of the profile over time; today the form at a first social sign-in asks only for the fields the provider didn't send.",
    feature: "social-login",
    planned: true,
  },
];

// What each stage's box says, a few words each.
const STAGES: Record<number, string> = {
  1: "Your fields. Bots stopped first.",
  2: "Passkey first, or Google or any OpenID Connect provider.",
  3: "Reset a forgotten password.",
  4: "Their profile, passkeys and password.",
  5: "Their own sign-ins and changes.",
  6: "Ask for more, later.",
};

// Where it runs, left to right.
const RUNS = [
  "Their browser",
  "Your app, on your domain",
  "Zitadel",
  "The database: our cloud or yours",
];

export default function B2CPage() {
  return (
    <SolutionPage
      slug="b2c"
      label="The account's life: sign up and sign in, which ship, then recover, manage, see activity and complete the profile later, which are planned, all in your app."
      parts={PARTS}
    >
      <div className="flex flex-col gap-6">
        <ol className="grid gap-3 sm:grid-cols-2 lg:grid-cols-6">
          {PARTS.map((part) => (
            <li key={part.n} className="flex min-w-0">
              <MapBox n={part.n} name={part.name} planned={part.planned} className="w-full">
                <p className="text-pretty text-text-secondary text-xs leading-5">
                  {STAGES[part.n]}
                </p>
              </MapBox>
            </li>
          ))}
        </ol>
        <div className="flex flex-col gap-2 rounded-xl border border-border-primary p-3.5">
          <ol className="flex flex-col items-stretch gap-1.5 text-text-secondary text-xs leading-5 sm:flex-row sm:flex-wrap sm:items-center">
            {RUNS.map((place, index) => (
              <li
                key={place}
                className="flex items-center gap-1.5 max-sm:flex-col max-sm:items-start"
              >
                {index > 0 && (
                  <span aria-hidden="true" className="text-text-muted">
                    <span className="sm:hidden">↓</span>
                    <span className="max-sm:hidden">→</span>
                  </span>
                )}
                <span className="rounded-md bg-tint/[0.06] px-2 py-1">{place}</span>
              </li>
            ))}
          </ol>
          <p className="text-text-muted text-xs leading-5">No redirect to a hosted page.</p>
        </div>
      </div>
    </SolutionPage>
  );
}
