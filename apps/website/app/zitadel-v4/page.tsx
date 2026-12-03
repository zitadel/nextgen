import type { Metadata } from "next";
import { StartButtons } from "../cta";
import { links } from "../links";
import og from "../og.jpg";
import { SiteFooter } from "../site-footer";
import { SiteHeader } from "../site-header";

// The page for Zitadel v4 customers: where their sign-in and docs are, that
// their setup keeps working, and how to try the new Zitadel at their own pace.
// It states only what is true on launch day. A support commitment for v4 (how
// long, which versions get fixes) is not decided yet: add it here once it is,
// in its own point, never as a vague promise.

const title = "For Zitadel v4 customers";
const description =
  "Where to sign in to Zitadel v4, where its docs are, and how to try the new Zitadel at your own pace.";

export const metadata: Metadata = {
  title,
  description,
  openGraph: {
    type: "website",
    siteName: "Zitadel",
    title,
    description,
    images: [{ url: og.src, width: og.width, height: og.height, alt: "Zitadel" }],
  },
  twitter: { card: "summary_large_image", title, description, images: [og.src] },
};

const LINK =
  "text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:decoration-text-primary";

const BUTTON =
  "inline-flex h-10 items-center rounded-xl px-4 font-semibold text-sm transition-colors";

export default function ZitadelV4Page() {
  return (
    <>
      <SiteHeader />
      <main className="px-6 pt-12 pb-20 md:pt-20 md:pb-28">
        <div className="mx-auto max-w-3xl">
          <h1 className="font-heading text-4xl text-text-primary leading-tight tracking-[-0.025em] md:text-5xl">
            Already on Zitadel v4? Nothing changes for you today.
          </h1>
          <p className="mt-4 text-base text-text-secondary leading-7 md:text-lg md:leading-8">
            Your instances, your users&apos; sign-ins and your plan work as they did yesterday. The
            new Zitadel runs next to v4, and you can try it whenever it suits you.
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
          </div>

          <dl className="mt-14 flex flex-col gap-6 text-base text-text-secondary leading-7">
            <div>
              <dt className="font-semibold text-text-primary">
                You sign in where you always have.
              </dt>
              <dd>
                The customer portal stays at{" "}
                <a href={links.v4SignIn} className={LINK}>
                  zitadel.com/signin
                </a>
                , and your bookmarks and the links in your emails keep working.
              </dd>
            </div>
            <div>
              <dt className="font-semibold text-text-primary">Your instances keep running.</dt>
              <dd>
                Your instances&apos; addresses, your apps&apos; settings and your users&apos;
                sign-ins don&apos;t change. Self-hosted v4 keeps its releases on GitHub.
              </dd>
            </div>
            <div>
              <dt className="font-semibold text-text-primary">
                Moving to the new Zitadel is a migration, not an upgrade.
              </dt>
              <dd>
                The new Zitadel is built anew, so a v4 setup doesn&apos;t turn into it by updating.
                Not everything v4 does is in it yet:{" "}
                <a href={links.chooseVersion} className={LINK}>
                  Choose a version
                </a>{" "}
                compares the two feature by feature.
              </dd>
            </div>
          </dl>

          <section
            aria-labelledby="try-title"
            className="mt-14 border-border-primary border-t pt-10"
          >
            <h2 id="try-title" className="font-heading text-2xl text-text-primary leading-tight">
              Try the new Zitadel at your own pace.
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
