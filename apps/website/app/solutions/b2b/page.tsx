import { PlannedTag } from "../../sections";
import {
  MapBox,
  type MapPart,
  PartNumber,
  SolutionPage,
  solutionMetadata,
} from "../../solution-page";

export const metadata = solutionMetadata("b2b");

// The tenancy map: your project as one data boundary, a team per customer
// in it with its own connections, your colleagues reaching it with their
// roles, and events underneath. What ships and what's planned:
// - ships: projects as data boundaries with teams inside, and project roles
//   (choose-version/features.ts: Multi-tenancy, Roles and grants, "Project
//   administration roles only"); an OpenID Connect connection on the
//   project, its button on the login for everyone (Single sign-on's
//   recorded run); events (Events' recorded run).
// - planned: connections that belong to a team, on the founder's word
//   (2026-11-30; today a connection belongs to the project); SAML identity
//   providers and SCIM 2.0 provisioning (features.ts' roadmap).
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
    name: "OpenID Connect on the project",
    sentence:
      "Today a customer's OpenID Connect provider connects to the whole project, so its button shows on your login for everyone.",
    feature: "single-sign-on",
  },
  {
    n: 4,
    name: "Each team's connections",
    sentence:
      "Each team gets connections of its own; today a connection belongs to the project, not a team.",
    feature: "single-sign-on",
    planned: true,
  },
  {
    n: 5,
    name: "SAML and SCIM",
    sentence:
      "A customer's SAML provider and SCIM directory join OpenID Connect; today only OpenID Connect providers connect.",
    feature: "scim",
    planned: true,
  },
  {
    n: 6,
    name: "Your colleagues",
    sentence:
      "Your colleagues reach the project as viewer, editor or admin; these roles are for your project, not your customers' people.",
    feature: "permissions",
  },
  {
    n: 7,
    name: "Events",
    sentence: "Every sign-in, change and API request is recorded as an event underneath.",
    feature: "events",
  },
];

const CUSTOMERS = [
  { name: "Acme", people: ["Ana Ruiz", "Ben Ito"] },
  { name: "Northwind", people: ["Cleo Park", "Dev Shah"] },
];

/** A connection's protocol, inside a team's planned connections: OIDC as part 4, SAML and SCIM as 5. */
function Protocol({ name, n }: { name: string; n?: number }) {
  return (
    <span
      data-part={n}
      className="inline-flex items-center gap-1.5 rounded-md border border-text-muted/40 border-dashed px-2 py-1 font-mono text-[0.6875rem] text-text-secondary leading-4"
    >
      {n && <PartNumber n={n} />}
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
      label="The tenancy map: your colleagues reach your project, which holds a team per customer, each with its own connections, over events."
      parts={PARTS}
    >
      <div className="flex flex-col gap-4">
        <div className="grid items-center gap-3 lg:grid-cols-[minmax(0,13rem)_auto_minmax(0,1fr)] lg:gap-4">
          <MapBox n={6} name="Your colleagues">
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
            <div
              data-part={3}
              className="flex flex-wrap items-center gap-2 rounded-lg border border-border-primary bg-background/40 px-3 py-2 text-text-secondary text-xs leading-5"
            >
              <PartNumber n={3} />
              <span className="font-mono">OIDC</span>
              <span>on the project, its button on your login for everyone</span>
            </div>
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
                    data-part={4}
                    className="flex flex-col gap-2 rounded-lg border border-text-muted/40 border-dashed p-2.5"
                  >
                    <p className="flex flex-wrap items-center gap-2 text-text-secondary text-xs leading-5">
                      <PartNumber n={4} />
                      Connections
                      <PlannedTag />
                    </p>
                    <div className="flex flex-wrap gap-1.5">
                      <Protocol name="OIDC" />
                      <Protocol name="SAML" n={5} />
                      <Protocol name="SCIM" n={5} />
                    </div>
                  </div>
                </MapBox>
              ))}
            </div>
          </MapBox>
          <MapBox n={7} name="Events" className="lg:col-start-3">
            <p className="text-text-secondary text-xs leading-5">
              Sign-ins, sessions, changes and API requests, for the whole project.
            </p>
          </MapBox>
        </div>
      </div>
    </SolutionPage>
  );
}
