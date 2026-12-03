import { StartButtons } from "../cta";
import { links } from "../links";
import { LINK, Placeholder, simpleMetadata } from "../simple-page";
import { SiteFooter } from "../site-footer";
import { SiteHeader } from "../site-header";

// The page for Zitadel v4 customers: first, that nothing about their setup,
// plan or contract changes and nothing is needed from them now; where they
// sign in and their docs; then how migration works, calmly and with no
// deadline (company-os' GTM strategy: never urgent, never "migration
// required" without saying how). It states only what is true on launch day.
// The migration guide, its tools and how long v4 is supported are not
// decided yet: they are Placeholders until they are, never vague promises.
// "The latest Zitadel" names the product beside v4; never "the new Zitadel".

export const metadata = simpleMetadata(
  "For Zitadel v4 customers",
  "Nothing changes for Zitadel v4 customers today: your setup, plan, contract and support stay as they are. Where to sign in, your docs, and how migration works.",
);

const BUTTON =
  "inline-flex h-10 items-center rounded-xl px-4 font-semibold text-sm transition-colors";

const H2 = "font-heading text-2xl text-text-primary leading-tight md:text-3xl";

/** What stays as it is, one line each. */
const UNCHANGED = [
  "Your instances, their addresses and your apps' settings",
  "Your users' sign-ins",
  "Your plan, your pricing and your contract",
  "Your SLA, support and response times",
  "Where you sign in, and the links in your emails",
];

/** How a move to the latest Zitadel goes, in order. */
const STEPS = [
  {
    title: "Check what you use.",
    body: (
      <>
        <a href={links.chooseVersion} className={LINK}>
          Choose a version
        </a>{" "}
        compares Zitadel v4 and the latest Zitadel feature by feature, so you see what&apos;s there
        today and what is still to come.
      </>
    ),
  },
  {
    title: "Try it on something small.",
    body: "A new app or a side project, with your agent or the CLI, while your v4 setup runs as it is.",
  },
  {
    title: "Plan the move with the guide and its tools.",
    body: "Step by step, with the tools that move your users and configuration, and both running side by side until you switch.",
  },
  {
    title: "Talk to us when you're ready.",
    body: (
      <>
        We help you plan the move and answer what the guide doesn&apos;t.{" "}
        <a href={links.contact} className={LINK}>
          Talk to us
        </a>
        .
      </>
    ),
  },
];

export default function ZitadelV4Page() {
  return (
    <>
      <SiteHeader current="zitadel-v4" />
      <main className="px-6 pt-12 pb-20 md:pt-20 md:pb-28">
        <div className="mx-auto max-w-3xl">
          <h1 className="font-heading text-4xl text-text-primary leading-tight tracking-[-0.025em] md:text-5xl">
            Already on Zitadel v4? Nothing changes for you today.
          </h1>
          <p className="mt-4 text-base text-text-secondary leading-7 md:text-lg md:leading-8">
            Zitadel v4 keeps running as it does, and you don&apos;t need to do anything now. The
            latest Zitadel runs next to it, for you to try whenever it suits you.
          </p>

          <div className="mt-10 flex flex-wrap items-center gap-3">
            <a
              href={links.v4SignIn}
              className={`${BUTTON} bg-text-primary text-background hover:opacity-85`}
            >
              Sign in to Zitadel v4
            </a>
            <a
              href={links.v4Docs}
              className={`${BUTTON} border border-border-secondary text-text-primary hover:bg-tint/[0.06]`}
            >
              Zitadel v4 docs
            </a>
            <a
              href="#migration"
              className={`${BUTTON} text-text-secondary hover:text-text-primary`}
            >
              How migration works
            </a>
          </div>

          {/* What stays the same, in the brand's colour like the pricing
              page's notice: the one thing a v4 customer must not miss. */}
          <section
            aria-labelledby="unchanged-title"
            className="mt-12 rounded-xl border border-brand/50 bg-brand/[0.08] px-6 py-5"
          >
            <h2 id="unchanged-title" className="font-semibold text-brand">
              What stays exactly as it is
            </h2>
            <ul className="mt-3 flex flex-col gap-1.5 text-[0.9375rem] text-text-secondary leading-6">
              {UNCHANGED.map((line) => (
                <li key={line} className="flex gap-2">
                  <span aria-hidden="true" className="text-brand">
                    ✓
                  </span>
                  {line}
                </li>
              ))}
            </ul>
            <p className="mt-4 border-brand/30 border-t pt-4 text-[0.9375rem] text-text-secondary leading-6">
              <strong className="font-semibold text-text-primary">No action needed now.</strong> At
              some point your setup moves to the latest Zitadel. When it does, you won&apos;t do it
              alone: you&apos;ll have the guide, the tools and our help, and the time to do it
              calmly.{" "}
              <a href="#migration" className={LINK}>
                How migration works
              </a>
            </p>
          </section>

          <section
            id="migration"
            aria-labelledby="migration-title"
            className="mt-16 scroll-mt-24 border-border-primary border-t pt-12"
          >
            <h2 id="migration-title" className={H2}>
              How migration works
            </h2>
            <p className="mt-3 text-base text-text-secondary leading-7">
              Moving from v4 is a migration, not an upgrade: the latest Zitadel is built anew, so a
              v4 setup doesn&apos;t turn into it by updating. There&apos;s no deadline today. You
              move once what you use is there, at a time that suits you.
            </p>
            <ol className="mt-8 flex flex-col gap-6">
              {STEPS.map((step, index) => (
                <li key={step.title} className="flex gap-4">
                  <span
                    aria-hidden="true"
                    className="flex size-7 shrink-0 items-center justify-center rounded-full border border-window-border font-mono text-text-secondary text-xs"
                  >
                    {index + 1}
                  </span>
                  <div className="text-base leading-7">
                    <p className="font-semibold text-text-primary">{step.title}</p>
                    <p className="text-text-secondary">{step.body}</p>
                  </div>
                </li>
              ))}
            </ol>
            <Placeholder className="mt-10">
              The migration guide, in the docs: what moves and how (users and their sign-in methods,
              teams, apps, roles, branding), the tools that do it, running v4 and the latest Zitadel
              side by side, and switching over. And how long v4 keeps getting fixes and support.
            </Placeholder>
          </section>

          <section
            aria-labelledby="try-title"
            className="mt-16 border-border-primary border-t pt-12"
          >
            <h2 id="try-title" className={H2}>
              Try the latest Zitadel at your own pace.
            </h2>
            <p className="mt-3 text-base text-text-secondary leading-7">
              Start on a new app or a side project, with your agent or the CLI. Your v4 setup stays
              as it is meanwhile.
            </p>
            <StartButtons placement="v4_page" start talk className="mt-6" />
          </section>
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
