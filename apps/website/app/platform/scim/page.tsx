import { FeatureSection, Points, SplitSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { featureOf, featurePath } from "../../platform";
import { CARD } from "../../stills";

export const metadata = featureMetadata("scim");

// Nothing of SCIM is built: no endpoint in the API, no command, no guide
// (choose-version/features.ts: SCIM 2.0 provisioning, on the roadmap). The
// page carries the Planned tag and says, in the future tense, how it will
// work, as the founder asked (2026-12-02: "we should just explain scim to
// team mappings"; no pointer to another version of Zitadel). The design is
// the identity model's draft (docs/design/api/identity-model.md,
// Connections): a customer's directory is a connection that provisions
// users into Zitadel; its mappings say how directory attributes become user
// properties, and where each config finds the shared subject, so a user the
// directory created signs in through the customer's provider without a
// linking step. The glossary's team-owned user (docs/design/glossary.md)
// is what ties such a person's lifecycle to the customer's team. How
// directory groups map is not settled there, so the page does not say.
// The picture is drawn, not recorded, and every name in it is made up.

const PEOPLE = ["Ana Ruiz", "Ben Ito", "Cleo Park"];

/** A list of people under a name: the directory's, or the team's. */
function People({ name, what, joining }: { name: string; what: string; joining?: string }) {
  return (
    <div className={`${CARD} min-w-0 flex-1 px-5 py-4`}>
      <p className="text-text-primary leading-6">{name}</p>
      <p className="text-text-muted text-xs leading-5">{what}</p>
      <ul className="mt-3 flex flex-col divide-y divide-window-border border-window-border border-t text-sm leading-6">
        {PEOPLE.map((person) => (
          <li key={person} className="py-2 text-text-secondary">
            {person}
          </li>
        ))}
        {joining && (
          <li className="flex items-center justify-between gap-3 py-2 text-text-primary">
            {joining}
            <span className="font-mono text-text-muted text-xs">new</span>
          </li>
        )}
      </ul>
    </div>
  );
}

/** Acme's directory beside Acme's team: the same people, and the one who just joined in both. */
function DirectoryAndTeam() {
  return (
    <div
      role="img"
      aria-label="Acme's directory and Acme's team in your app hold the same people; someone added to the directory appears in the team."
      className="flex flex-col items-stretch gap-3 sm:flex-row sm:items-center"
    >
      <People name="Acme's directory" what="Okta or Entra ID" joining="Dev Shah" />
      <span
        aria-hidden="true"
        className="mx-auto h-6 w-px shrink-0 bg-border-secondary sm:h-px sm:w-8"
      />
      <People name="Acme" what="Team in your app" joining="Dev Shah" />
    </div>
  );
}

export default function ScimPage() {
  return (
    <FeatureFrame slug="scim" wide>
      <SplitSection
        id="sync"
        title="Acme hires someone, and they're in Acme's team."
        line="A customer will connect its directory to its team in your app. People it adds will join the team, and people it removes will leave."
        lead
      >
        <DirectoryAndTeam />
      </SplitSection>

      <FeatureSection id="mapping" title="How a directory will map to a team.">
        <Points
          as="cards"
          items={[
            {
              lead: "One directory, one team.",
              line: "Each customer's directory will feed that customer's team and no other.",
            },
            {
              lead: "Their attributes, your fields.",
              line: "You will decide which directory attribute fills which field of your user.",
            },
            {
              lead: "One person, one account.",
              line: "Someone the directory created will sign in with the same customer's sign-in, with nothing to link.",
            },
          ]}
        />
        {/* What works in its place today. */}
        <p className="mt-12 max-w-3xl text-pretty text-[0.9375rem] text-text-secondary leading-6 md:mt-16">
          <strong className="font-medium text-text-primary">Until it ships.</strong> A customer's
          own sign-in creates each person the first time they sign in.{" "}
          <a
            href={featurePath("enterprise-sso")}
            className="text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:decoration-text-primary"
          >
            See {featureOf("enterprise-sso").name}
          </a>
          .
        </p>
      </FeatureSection>
    </FeatureFrame>
  );
}
