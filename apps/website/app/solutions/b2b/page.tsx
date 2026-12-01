import { PlannedTag } from "../../sections";
import {
  MapBox,
  type MapPart,
  PartNumber,
  SolutionPage,
  solutionMetadata,
} from "../../solution-page";

export const metadata = solutionMetadata("b2b");

// One project, a team for every customer: your project as one data
// boundary, a team per customer in it with its own connections, your
// colleagues reaching it with their roles, and events underneath. What
// ships and what's planned:
// - ships: projects as data boundaries with teams inside, and project roles
//   (choose-version/features.ts: Multi-tenancy, Roles and grants, "Project
//   administration roles only"); an OpenID Connect connection on the
//   project, its button on the login for everyone (Single sign-on's
//   recorded run); events (Events' recorded run).
// - planned, all in the one Connections part: connections that belong to a
//   team, on the founder's word (2026-11-30; today a connection belongs to
//   the project); SAML identity providers and SCIM 2.0 provisioning
//   (features.ts' roadmap). Its sentence says what works today.
// Nothing here claims roles for your customers' admins or your app's users,
// customers managing their own team, or people landing in their team at
// sign-in. Every name is made up.
const PARTS: readonly MapPart[] = [
  {
    n: 1,
    name: "Your project",
    sentence: "Your project is one data boundary, and every customer lives inside it.",
    feature: "teams",
  },
  {
    n: 2,
    name: "A team per customer",
    sentence: "Each customer is a team inside your project, with its own people.",
    feature: "teams",
  },
  {
    n: 3,
    name: "Connections",
    sentence:
      "Each team will get its own connections to its company's systems: OpenID Connect, SAML and SCIM. Today one works: an OpenID Connect provider, connected to the whole project, so its button shows on your login for everyone.",
    feature: "single-sign-on",
    planned: true,
  },
  {
    n: 4,
    name: "Your colleagues",
    sentence:
      "Your colleagues reach the project as viewer, editor or admin; these roles are for your project, not your customers' people.",
    feature: "permissions",
  },
  {
    n: 5,
    name: "Events",
    sentence: "Every sign-in, change and API request is recorded as an event underneath.",
    feature: "events",
  },
];

const CUSTOMERS = [
  { name: "Acme", people: ["Ana Ruiz", "Ben Ito"] },
  { name: "Northwind", people: ["Cleo Park", "Dev Shah"] },
];

/** A connection's protocol inside a team's connections: solid for the one that works today. */
function Protocol({ name, works = false }: { name: string; works?: boolean }) {
  return (
    <span
      className={`inline-flex items-center rounded-md border px-2 py-1 font-mono text-[0.6875rem] leading-4 ${
        works
          ? "border-border-primary bg-tint/[0.06] text-text-primary"
          : "border-text-muted/40 border-dashed text-text-secondary"
      }`}
    >
      {name}
    </span>
  );
}

/** The arrow from one part to the next: across from a laptop up, down below. */
function Arrow() {
  return (
    <span aria-hidden="true" className="flex items-center justify-center text-text-muted">
      <span className="lg:hidden">↓</span>
      <span className="hidden lg:inline">→</span>
    </span>
  );
}

export default function B2BPage() {
  return (
    <SolutionPage
      slug="b2b"
      label="Your colleagues reach your project, which holds a team per customer, each with its own connections, over events."
      parts={PARTS}
    >
      <div className="grid items-center gap-3 lg:grid-cols-[minmax(0,13rem)_auto_minmax(0,1fr)] lg:gap-4">
        <MapBox n={4} name="Your colleagues">
          <ul className="flex flex-wrap gap-1.5">
            {["viewer", "editor", "admin"].map((role) => (
              <li
                key={role}
                className="rounded-md bg-tint/[0.06] px-2 py-0.5 font-mono text-[0.6875rem] text-text-secondary"
              >
                {role}
              </li>
            ))}
          </ul>
        </MapBox>
        <Arrow />
        <MapBox n={1} name="Your project" className="gap-4">
          <div className="grid gap-3 sm:grid-cols-2">
            {CUSTOMERS.map((customer) => (
              <MapBox key={customer.name} n={2} name={`Team ${customer.name}`}>
                <ul className="flex flex-wrap gap-1.5">
                  {customer.people.map((person) => (
                    <li
                      key={person}
                      className="rounded-full bg-tint/[0.06] px-2 py-0.5 text-text-secondary text-xs"
                    >
                      {person}
                    </li>
                  ))}
                </ul>
                <div
                  data-part={3}
                  className="flex flex-col gap-2 rounded-lg border border-text-muted/40 border-dashed p-2.5"
                >
                  <p className="flex flex-wrap items-center gap-2 text-text-secondary text-xs leading-5">
                    <PartNumber n={3} />
                    Connections
                    <PlannedTag />
                  </p>
                  <div className="flex flex-wrap gap-1.5">
                    <Protocol name="OIDC" works />
                    <Protocol name="SAML" />
                    <Protocol name="SCIM" />
                  </div>
                </div>
              </MapBox>
            ))}
          </div>
          <p className="text-text-muted text-xs leading-5">
            Today an OpenID Connect provider connects to the whole project.
          </p>
        </MapBox>
        <MapBox n={5} name="Events" className="lg:col-start-3">
          <p className="text-text-secondary text-xs leading-5">
            Sign-ins, sessions, changes and API requests, for the whole project.
          </p>
        </MapBox>
      </div>
    </SolutionPage>
  );
}
