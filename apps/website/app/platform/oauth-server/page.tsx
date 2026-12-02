import { Fragment } from "react";
import { OAuthSwitchPicture } from "../../feature-pictures";
import { FeatureSection, Points, SECTION_TITLE, SplitSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { MapNode } from "../../platform-map";
import { CARD } from "../../stills";

export const metadata = featureMetadata("oauth-server");

// The page says that Zitadel is your OAuth 2.1 and OpenID Connect server:
// your other apps sign people in through your app's own address. The
// founder asked that this be clear, and that the page no longer say sign-in
// through it is not there (2026-12-02: "the oauth server will also be able
// to sign in at that point", the release this site goes out with).
// What backs the words: ADR 082 (accepted), OAuth 2.1 with OpenID Connect,
// the authorization code flow with PKCE, the issuer at the login
// application's origin, applications and their clients as files in the
// release, and claims from the user schema. What CLI 0.10.0 already ships
// (apps/cli/CHANGELOG.md; apps/docs/content/docs/guides/enable-oauth.mdx):
// `settings oauth enable` writes the switch, `deploy` ships it and the
// applications declared in .zitadel/applications/, and the issuer's
// metadata answers at the app's own address. Public clients, refresh
// tokens, consent, protected APIs, MCP and service clients come later in
// ADR 082's sequence and are not on the page.
// The lead's picture is drawn: the two clients are the recorded runs' (the
// admin dashboard of the OAuth deploy, the support assistant of the
// application call, showcase/runs.ts), the next one dashed. The metadata is
// as the docs give it (hoods.tsx), the switch the recorded run's.

const CLIENTS = [
  { mark: "Ad", name: "Admin dashboard", dashed: false },
  { mark: "Su", name: "Support assistant", dashed: false },
  { mark: "+", name: "Your next app", dashed: true },
];

const LINE = "h-px min-w-6 flex-1 bg-border-secondary";
const LABEL = "font-mono text-text-muted text-xs leading-5";

/** Your server, the one place every app sends people: its address and the two protocols it speaks. */
function Server({ className = "", rows }: { className?: string; rows?: number }) {
  return (
    <span
      className={`${CARD} flex flex-col justify-center px-6 py-5 ${className}`}
      style={rows ? { gridRow: `span ${rows}` } : undefined}
    >
      <span className="font-mono text-sm text-text-primary leading-6">app.example.com</span>
      <span className="text-text-muted text-xs leading-5">Your app's own address</span>
      <span className="mt-3 flex flex-col divide-y divide-window-border border-window-border border-t text-sm leading-6">
        <span className="py-2 text-text-secondary">OAuth 2.1</span>
        <span className="py-2 text-text-secondary">OpenID Connect</span>
      </span>
    </span>
  );
}

/**
 * What the server is for: on the left the apps that connect, each a client,
 * the next one dashed; in the middle your server at your own address; on
 * the right the people who sign in once. Below a laptop the parts stand one
 * under another.
 */
function Hub() {
  const middle = Math.floor(CLIENTS.length / 2);
  return (
    <div
      role="img"
      aria-label="Your admin dashboard, your support assistant and your next app each connect as a client to one OAuth 2.1 and OpenID Connect server at your app's own address, where your users sign in once."
      className="mx-auto w-full max-w-4xl"
    >
      <div className="hidden grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-y-3 lg:grid">
        <span className={LABEL}>Your apps</span>
        <span className={`${LABEL} text-center`}>Your server</span>
        <span className={`${LABEL} text-right`}>Your users</span>
        {CLIENTS.map(({ mark, name, dashed }, index) => (
          <Fragment key={name}>
            <span className="flex items-center">
              <MapNode mark={mark} name={name} what="Client" dashed={dashed} />
              <span className={LINE} />
            </span>
            {index === 0 && <Server className="w-64 self-stretch" rows={CLIENTS.length} />}
            {index === middle ? (
              <span className="flex items-center">
                <span className={LINE} />
                <MapNode mark="1" name="One sign-in" what="For every app" />
              </span>
            ) : (
              <span />
            )}
          </Fragment>
        ))}
      </div>
      <div className="flex flex-col gap-3 lg:hidden">
        {CLIENTS.map(({ mark, name, dashed }) => (
          <MapNode key={name} mark={mark} name={name} what="Client" dashed={dashed} fill />
        ))}
        <Server />
        <MapNode mark="1" name="One sign-in" what="For every app" fill />
      </div>
    </div>
  );
}

export default function OAuthServerPage() {
  return (
    <FeatureFrame
      slug="oauth-server"
      docs={{ title: "Turn on the OAuth authorization server", href: "/docs/guides/enable-oauth" }}
      wide
    >
      <section
        id="what"
        aria-labelledby="what-title"
        className="scroll-mt-20 overflow-x-clip px-6 pt-10 pb-16 md:pt-16 md:pb-28"
      >
        <div className="brand-stage brand-noise mx-auto max-w-6xl overflow-hidden rounded-3xl border border-border-primary px-6 py-14 md:px-12 md:py-20">
          <header className="mx-auto flex max-w-2xl flex-col items-center gap-5 text-center">
            <h2 id="what-title" className={SECTION_TITLE}>
              One sign-in for everything you build.
            </h2>
            <p className="max-w-xl text-pretty text-lg text-text-secondary leading-8">
              Zitadel is your OAuth 2.1 and OpenID Connect server. Your dashboard, your assistant
              and your next app send people to your own address to sign in.
            </p>
          </header>
          <div className="mt-12 md:mt-16">
            <Hub />
          </div>
        </div>
      </section>

      <SplitSection
        id="address"
        bare
        title="It answers at your app's own address."
        line="The issuer is your domain, not ours. This is what it tells an app that connects."
        flip
      >
        {HOODS["oauth-server"].artifact}
      </SplitSection>

      <FeatureSection
        id="clients"
        band
        title="You declare what may connect."
        line="Each app that connects is a client, and nothing connects that you didn't declare."
      >
        <Points
          as="cards"
          items={[
            {
              lead: "Each app is a client.",
              line: "Give your dashboard its own client: a file in your repo, its secret a project variable.",
            },
            {
              lead: "A standard flow.",
              line: "The authorization code flow with PKCE, which the OAuth library you already use speaks.",
            },
            {
              lead: "Your user model in the token.",
              line: "What an app learns about a person comes from the fields you defined.",
            },
          ]}
        />
      </FeatureSection>

      <SplitSection
        id="switch"
        bare
        title="You turn it on with one switch."
        line="The switch is a file in your repo, and it goes live as a release. Off is one change too."
      >
        <OAuthSwitchPicture />
      </SplitSection>
    </FeatureFrame>
  );
}
