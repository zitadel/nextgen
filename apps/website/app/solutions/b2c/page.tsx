import { PlannedTag } from "../../sections";
import { MapBox, type MapPart, SolutionPage, solutionMetadata } from "../../solution-page";

export const metadata = solutionMetadata("b2c");

// Every stage of an account, in six: the two that ship drawn large, the
// four that don't as one quieter row of what comes next. What ships and
// what's planned:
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
    quiet: true,
  },
  {
    n: 4,
    name: "Manage",
    sentence:
      "People change their own profile, passkeys and password; today the only signed-in screen is a session card that signs them out.",
    feature: "embedded-login",
    planned: true,
    quiet: true,
  },
  {
    n: 5,
    name: "See activity",
    sentence:
      "People see their own sign-ins and changes; today events are for the people who run your project.",
    feature: "events",
    planned: true,
    quiet: true,
  },
  {
    n: 6,
    name: "Complete the profile later",
    sentence:
      "Your app asks for more of the profile over time; today the form at a first social sign-in asks only for the fields the provider didn't send.",
    feature: "social-login",
    planned: true,
    quiet: true,
  },
];

// What each stage's box holds: for the two that ship, what it's made of;
// for the rest, a few words.
const MADE_OF: Record<number, readonly string[]> = {
  1: ["In your app", "Your own fields", "Bots stopped first"],
  2: ["Passkeys first", "Google", "Any OpenID Connect provider"],
};

const NEXT: Record<number, string> = {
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

/** The arrow from one stage to the next: across from a tablet up, down below. */
function Arrow() {
  return (
    <span aria-hidden="true" className="flex items-center justify-center text-text-muted">
      <span className="sm:hidden">↓</span>
      <span className="max-sm:hidden">→</span>
    </span>
  );
}

export default function B2CPage() {
  const shipped = PARTS.filter((part) => !part.planned);
  const planned = PARTS.filter((part) => part.planned);
  return (
    <SolutionPage
      slug="b2c"
      label="An account's stages: sign up and sign in, which ship, then recover, manage, see activity and complete the profile later, which are planned, all in your app."
      parts={PARTS}
    >
      <div className="flex flex-col gap-4">
        <div className="grid items-stretch gap-3 sm:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] sm:gap-4">
          {shipped.map((part, index) => (
            <div key={part.n} className="contents">
              {index > 0 && <Arrow />}
              <MapBox n={part.n} name={part.name} large>
                <ul className="flex flex-wrap gap-1.5">
                  {(MADE_OF[part.n] ?? []).map((piece) => (
                    <li
                      key={piece}
                      className="rounded-md bg-tint/[0.06] px-2.5 py-1 text-sm text-text-secondary leading-5"
                    >
                      {piece}
                    </li>
                  ))}
                </ul>
              </MapBox>
            </div>
          ))}
        </div>
        <div className="flex flex-col gap-3 rounded-xl border border-text-muted/30 border-dashed p-3.5">
          <p className="flex items-center gap-2 text-text-muted text-xs leading-5">
            <PlannedTag />
            Next in an account's life
          </p>
          <ol className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
            {planned.map((part) => (
              <li key={part.n} className="flex min-w-0">
                <MapBox n={part.n} name={part.name} planned tag={false} className="w-full">
                  <p className="text-pretty text-text-muted text-xs leading-5">{NEXT[part.n]}</p>
                </MapBox>
              </li>
            ))}
          </ol>
        </div>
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
