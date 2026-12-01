import { FeatureSection, SplitSection, Tile, Tiles } from "../../feature-sections";
import { ComingNext, FeatureFrame, featureMetadata } from "../../feature-story";
import {
  claimMapping,
  firstSignIn,
  labelOf,
  type Property,
  RECORDED,
} from "../../showcase/acme-mapping";
import { ENTRY_SCREENS } from "../../showcase/sessions";
import { CARD, LoginStill } from "../../stills";

export const metadata = featureMetadata("social-login");

// The page is about the accounts people already have, and what a provider
// knows landing in your own fields, in two statements over stills. The
// first shows the login the Sign-in methods run deployed with Google on
// (showcase/sessions.ts); its points are what the docs say works today
// (apps/docs/content/docs/guides/social-sign-in.mdx). The second is the
// recorded first sign-in through the made-up Acme ID
// (showcase/acme-mapping.ts): what it sent, the field each claim fills, and
// the user that came of it. Coming next is the roadmap's
// (choose-version/features.ts).

// The recorded mapping as rows: the claim, what Acme ID sent for it, and the field it fills.
const MAPPED = Object.entries(claimMapping(RECORDED.mapping)).map(([property, claim]) => ({
  claim,
  sent: String(RECORDED.sent[claim] ?? ""),
  property: property as Property,
}));
const OUTCOME = firstSignIn(RECORDED);
const CREATED = OUTCOME.kind === "created" ? Object.entries(OUTCOME.attributes) : [];

export default function SocialLoginPage() {
  return (
    <FeatureFrame
      slug="social-login"
      docs={{ title: "Add social sign-in", href: "/docs/guides/social-sign-in" }}
      wide
    >
      <SplitSection
        id="providers"
        title="You add the accounts people already have."
        line="Google, or any OpenID Connect provider, joins your sign-in in one change."
        points={[
          {
            lead: "Google by name.",
            line: "Sign-in and sign-up show Continue with Google once you deploy.",
          },
          {
            lead: "Any OpenID Connect provider.",
            line: "Its button joins sign-in under the name you choose.",
          },
          {
            lead: "Secrets stay out of files.",
            line: "A provider's client secret is stored on the project.",
          },
        ]}
        lead
      >
        <LoginStill
          screen={ENTRY_SCREENS.WG}
          label="The login with a Continue with Google button"
        />
      </SplitSection>

      <FeatureSection
        id="mapping"
        title="You decide what a provider fills in."
        line="Map what the provider sends to your own fields. A first sign-in creates the user with them."
      >
        <Tiles columns="2-1">
          <Tile
            lead="Each claim, one field."
            line="The connection's file says which claim fills which of your fields."
          >
            <table className="mx-auto w-full max-w-xl text-left text-sm leading-6">
              <thead>
                <tr className="text-text-muted">
                  <th className="pb-3 font-normal">Acme ID sends</th>
                  <th className="w-10 pb-3">
                    <span className="sr-only">fills</span>
                  </th>
                  <th className="pb-3 font-normal">Your field</th>
                </tr>
              </thead>
              <tbody>
                {MAPPED.map(({ claim, sent, property }) => (
                  <tr key={claim} className="border-border-primary border-t">
                    <td className="py-3 pr-4">
                      <span className="font-mono text-text-muted text-xs">{claim}</span>{" "}
                      <span className="text-text-secondary">{sent}</span>
                    </td>
                    <td aria-hidden="true" className="py-3 text-text-muted">
                      →
                    </td>
                    <td className="py-3 text-text-primary">{labelOf(property)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Tile>
          <Tile
            lead="A user, with no form."
            line="Riley's first sign-in created the account, department included."
          >
            <div className={`${CARD} mx-auto max-w-[19rem] px-5 py-4`}>
              <p className="text-text-primary leading-6">Riley Chen</p>
              <dl className="mt-3 flex flex-col gap-1.5 text-[0.8125rem] leading-5">
                {CREATED.map(([name, value]) => (
                  <div key={name} className="flex justify-between gap-4">
                    <dt className="font-mono text-text-muted">{name}</dt>
                    <dd className="min-w-0 truncate text-text-secondary">{value}</dd>
                  </div>
                ))}
              </dl>
            </div>
          </Tile>
        </Tiles>
      </FeatureSection>

      <ComingNext
        items={[
          "Ready-made GitHub, GitLab, Microsoft and Apple providers.",
          "Plain OAuth 2.0 providers.",
          "SAML identity providers.",
        ]}
      />
    </FeatureFrame>
  );
}
