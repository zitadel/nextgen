import { TeamsPicture } from "../../feature-pictures";
import { FeatureSection, Points, SECTION_TITLE, SplitSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { Logo } from "../../logo";
import { type FeatureSlug, featureOf, featurePath } from "../../platform";
import { loginWithAcmeSso } from "../../showcase/sessions";
import {
  MapBadge,
  MapBranch,
  MapFork,
  MapLayer,
  MapLine,
  MapNode,
  MapStop,
} from "../../platform-map";
import { LoginStill } from "../../stills";

export const metadata = featureMetadata("multi-tenancy");

// Multi-tenancy's own page: how it fits together, as one map of nodes and
// lines (platform-map.tsx: Zitadel, your project, a team per customer, each
// team's people), then what a team is and what it lets you do for a
// customer, as bold statements over stills. What ships and what's planned:
// - ships: projects as data boundaries with teams inside, created from the
//   CLI or the API (choose-version/features.ts: Multi-tenancy;
//   apps/api/api/openapi/endpoints/teams): a name unique in the project
//   whatever its case, and a deactivate that ends its memberships,
//   deactivates the users it owns and leaves it readable; project roles
//   ("Project administration roles only"); an OpenID Connect connection on
//   the project, its button on the login for everyone (Single sign-on's
//   recorded run); events; releases.
// - planned, named once, in single sign-on's "Not yet" point: connections
//   that belong to a team, on the founder's word (2026-11-30; today a
//   connection belongs to the project), SAML identity providers and
//   SCIM 2.0 provisioning (features.ts' roadmap).
// A team has no admins, sign-in or brand of its own (those belong to the
// project), and nobody can be invited into one yet
// (apps/docs/content/docs/concepts/access-and-memberships.mdx), so nothing
// here claims roles for your customers' admins or your app's users,
// customers managing their own team, people invited into a team, or people
// landing in their team at sign-in. Every name but Acme's team is made up;
// Acme's is the recorded run's.

/** A feature's page as a way on, by the feature's name. */
function see(slug: FeatureSlug) {
  return { href: featurePath(slug), label: `See ${featureOf(slug).name}` };
}

const TEAMS = [
  { name: "Acme", people: ["Ana Ruiz", "Ben Ito"] },
  { name: "Northwind", people: ["Cleo Park", "Dev Shah"] },
];

/**
 * How multi-tenancy fits together (platform-map.tsx): Zitadel, your one
 * project, a team per customer, and each team's people. The last team is
 * the next customer's, dashed.
 */
function TeamsMap() {
  return (
    <div
      role="img"
      aria-label="Zitadel holds your project. Your project holds a team for each customer, Acme and Northwind. Each team holds that customer's people."
      className="flex flex-col lg:flex-row lg:items-center lg:justify-center"
    >
      <MapStop layer="Zitadel">
        <MapBadge>
          <Logo id="teams-map-logo" className="h-4 w-auto xl:h-[1.125rem]" />
        </MapBadge>
      </MapStop>
      <MapLine />
      <MapStop layer="Project">
        <MapNode mark="my" name="myapp" what="Your one project" />
      </MapStop>
      <MapLine long />
      <MapFork>
        {TEAMS.map(({ name, people }, index) => (
          <MapBranch
            key={name}
            at={index === 0 ? "first" : "middle"}
            layer={index === 0 ? "Teams" : undefined}
            // Teams with people share a width, so the people line up.
            node={
              <span className="block w-fit lg:w-40 xl:w-44">
                <MapNode mark={name[0]} name={name} what="Team" fill />
              </span>
            }
          >
            <span
              aria-hidden="true"
              className="hidden h-px w-8 bg-border-secondary lg:block xl:w-12"
            />
            <span className="relative flex flex-wrap gap-1.5 pl-1 lg:items-center lg:self-stretch lg:pl-0">
              {index === 0 && <MapLayer>People</MapLayer>}
              {people.map((person) => (
                <span
                  key={person}
                  className="whitespace-nowrap rounded-full border border-border-primary px-2.5 py-1 text-text-secondary text-xs leading-4 xl:px-3 xl:py-1.5 xl:text-[0.8125rem]"
                >
                  {person}
                </span>
              ))}
            </span>
          </MapBranch>
        ))}
        <MapBranch
          at="last"
          node={<MapNode mark="+" name="Your next customer" what="Team" dashed />}
        />
      </MapFork>
    </div>
  );
}

// What each layer of the map is, in a row each.
const LAYERS: readonly (readonly [term: string, text: string])[] = [
  [
    "Project",
    "One for your app. The login, the sign-in methods and your colleagues' roles are set here, once, for every customer.",
  ],
  ["Team", "One per customer, with a name no other team in the project can take."],
  ["People", "Your project's users. A customer's people belong to its team."],
  ["Best for", "Software you sell to companies, where every customer brings several people."],
];

export default function MultiTenancyPage() {
  const [withAcme] = loginWithAcmeSso.screens;
  return (
    <FeatureFrame
      slug="multi-tenancy"
      docs={{ title: "Teams API", href: "/docs/reference/api/teams" }}
      wide
    >
      <section
        aria-labelledby="model-title"
        className="scroll-mt-20 overflow-x-clip px-6 pt-10 pb-16 md:pt-16 md:pb-28"
      >
        <div className="mx-auto max-w-6xl">
          <div className="border border-border-primary px-4 py-10 sm:px-10 lg:py-24">
            <TeamsMap />
          </div>
          <div className="mt-12 grid gap-x-16 gap-y-8 md:mt-16 lg:grid-cols-2">
            <h2 id="model-title" className={`max-w-xl ${SECTION_TITLE}`}>
              Your project holds the rules. A team holds a customer's people.
            </h2>
            <dl className="border-border-primary border-t">
              {LAYERS.map(([term, text]) => (
                <div
                  key={term}
                  className="grid gap-x-6 gap-y-1 border-border-primary border-b py-4 sm:grid-cols-[6rem_minmax(0,1fr)]"
                >
                  <dt className="text-sm text-text-muted leading-6">{term}</dt>
                  <dd className="text-pretty text-[0.9375rem] text-text-secondary leading-6">
                    {text}
                  </dd>
                </div>
              ))}
            </dl>
          </div>
        </div>
      </section>

      <SplitSection
        id="team"
        bare
        title="A team is the customer's, start to finish."
        line="Use a team for customers who share your app’s login and configuration. Use separate projects when users, sessions and credentials must stay apart."
        points={[
          {
            lead: "A name only it has.",
            line: "No other team in the project can take it, whatever the case: a second team called acme was refused.",
          },
          {
            lead: "Its own people.",
            line: "A roster membership groups an existing user with a customer. Lifecycle ownership determines whether deactivating that team also deactivates the user.",
          },
          {
            lead: "A record that stays.",
            line: "Turn a team off when a customer leaves. Its memberships end, the users it owns are deactivated, and the team stays on record.",
          },
        ]}
        flip
      >
        <TeamsPicture />
      </SplitSection>

      <SplitSection
        id="onboard"
        band
        bare
        title="You onboard a customer in one request."
        line="Your app creates the team when a customer signs up. Your agent or the CLI does it in one command."
      >
        {HOODS.teams.artifact}
      </SplitSection>

      <SplitSection
        id="work-accounts"
        title="Their people sign in with their work accounts."
        line="Connect a customer's OpenID Connect provider, and its button is on your login."
        points={[
          {
            lead: "Any OpenID Connect provider.",
            line: "The connection is files in your repo that you review and roll back. The secret never lands in one.",
          },
          {
            lead: "Not yet: a connection for each team.",
            line: "Today a connection belongs to the project, so its button shows for everyone. A connection per team, SAML and SCIM are planned.",
          },
        ]}
        more={see("enterprise-sso")}
        flip
      >
        {withAcme && (
          <LoginStill screen={withAcme} label="The login with a Continue with Acme SSO button" />
        )}
      </SplitSection>

      <FeatureSection id="your-side" title="And your own side stays in order.">
        <Points
          as="cards"
          items={[
            {
              lead: "Roles for your colleagues.",
              line: "Viewer, editor or admin on your project. They are your team's roles, not your customers'.",
              more: see("project-access"),
            },
            {
              lead: "An answer when a customer asks.",
              line: "Narrow events to the affected user, then follow the checks for that sign-in.",
              more: see("events"),
            },
            {
              lead: "Review changes to shared configuration.",
              line: "Preview a change to the project’s login before deploying it to your customers.",
              more: see("releases"),
            },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
