import { FeatureSection, Points, SplitSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { featureOf, featurePath } from "../../platform";
import { firstSignIn, RECORDED } from "../../showcase/acme-mapping";
import { loginWithAcmeSso } from "../../showcase/sessions";
import { CARD, LoginStill } from "../../stills";

export const metadata = featureMetadata("enterprise-sso");

// The page is about a customer's own sign-in coming into your app, told from
// the side of the customer's people: they sign in with their work accounts,
// and their first sign-in makes them a user with what their directory
// knows. It tells the front page's second story (stories.tsx).
// The first picture is the login with Acme's button as the recorded run
// left it (showcase/sessions.ts, showcase/runs.ts); the second is the user
// the recorded first sign-in through the made-up Acme ID created
// (showcase/acme-mapping.ts), which Social login's page shows beside its
// mapping. Only OpenID Connect providers connect today
// (apps/docs/content/docs/guides/social-sign-in.mdx).
// Not built, named once in the "Not yet" point: connections that belong to
// a team, on the founder's word (2026-11-30; today a connection belongs to
// the project, so its button shows for everyone), and SAML, LDAP and
// directory sync (choose-version/features.ts' roadmap).
// The files a connection writes and switching one off are not on the page:
// the founder found such things an admin's matter (2026-12-01), and the
// docs' guide has them.

const OUTCOME = firstSignIn(RECORDED);
const CREATED = OUTCOME.kind === "created" ? Object.entries(OUTCOME.attributes) : [];

export default function EnterpriseSsoPage() {
  const [withAcme] = loginWithAcmeSso.screens;
  return (
    <FeatureFrame
      slug="enterprise-sso"
      docs={{
        title: "Connect an OpenID Connect provider",
        href: "/docs/guides/social-sign-in#connect-any-other-openid-connect-provider",
      }}
      wide
    >
      <SplitSection
        id="work-accounts"
        title="Acme's people sign in with their work accounts."
        line="Connect Acme's identity provider once, and its button is on your login. Their passwords and their rules stay with Acme."
        lead
      >
        {withAcme && (
          <LoginStill screen={withAcme} label="The login with a Continue with Acme SSO button" />
        )}
      </SplitSection>

      <SplitSection
        id="first-sign-in"
        band
        title="Their first sign-in makes them a user."
        line="Nobody at Acme fills in a form. What Acme's directory knows about a person lands in your own fields."
        more={{
          href: featurePath("social-login"),
          label: `How fields are filled: see ${featureOf("social-login").name}`,
        }}
        flip
      >
        <div
          role="img"
          aria-label="Riley Chen, the user a first sign-in through Acme's provider created"
          className={`${CARD} mx-auto max-w-sm px-6 py-5`}
        >
          <p className="font-heading text-lg text-text-primary leading-7 tracking-[-0.01em]">
            Riley Chen
          </p>
          <p className="text-sm text-text-muted leading-6">Created at first sign-in</p>
          <dl className="mt-4 flex flex-col divide-y divide-window-border border-window-border border-t text-[0.8125rem] leading-5">
            {CREATED.map(([name, value]) => (
              <div key={name} className="flex justify-between gap-4 py-2.5">
                <dt className="font-mono text-text-muted">{name}</dt>
                <dd className="min-w-0 truncate text-text-secondary">{value}</dd>
              </div>
            ))}
          </dl>
        </div>
      </SplitSection>

      <FeatureSection id="connections" title="A connection for each customer who asks.">
        <Points
          as="rows"
          items={[
            {
              lead: "Any OpenID Connect provider.",
              line: "Okta, Entra ID or a provider of their own: if it speaks OpenID Connect, it connects.",
            },
            {
              lead: "Reviewed like code.",
              line: "A connection is a change you read before it ships. The provider's secret never lands in a file.",
            },
            {
              lead: "Not yet: one for each team.",
              line: "Today a connection belongs to your project, so its button shows for everyone. A connection per team, SAML, LDAP and directory sync are planned.",
            },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
