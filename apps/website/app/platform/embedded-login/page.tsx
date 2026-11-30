import { BrandFrame } from "../../brand-frame";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";

export const metadata = featureMetadata("embedded-login");

// You own the experience, Zitadel owns the security. The story is the step
// after the front page's first, which links here: the login's look set in
// the app's own stylesheet with its --zl-* tokens
// (apps/docs/content/docs/guides/customize-design.mdx). No CLI command makes
// that change, so the story names the file, app/globals.css, where a command
// would show, and has no recorded run; its picture is the stylesheet and the
// login, live. The asks are what the docs say works today: a step added
// between two others (guides/edit-login-flow.mdx), and a second flow the
// partner pages select by `flow-name` while the rest keep the project
// default (packages/config/defaults/README-flows.md). What Zitadel owns is
// the flow API's (apps/api/api/openapi/endpoints/flows): the server checks
// each step's input, returns the next step, gates password and passkey
// sign-ups behind a proof of work and a rate limit, and ends in the session.
export default function EmbeddedLoginPage() {
  return (
    <FeatureStoryPage
      slug="embedded-login"
      content={{
        story: {
          title: "The login works, but it doesn't look like your app.",
          ask: "Make the login match our brand.",
          result:
            "Your login takes your colors, corners and type from your own stylesheet. There's nothing to deploy.",
          runs: [],
          file: "app/globals.css",
          picture: <BrandFrame reserve="26rem" />,
        },
        asks: [
          {
            ask: "Ask for the company on a screen of its own.",
            outcome: "Sign-up gets a step between the form and the password, once you deploy.",
          },
          {
            ask: "Give the partner portal its own sign-in.",
            outcome:
              "A second flow with its own steps. The partner pages name it, and the rest of your app keeps the one it has.",
          },
        ],
        owns: {
          you: [
            "The look: colors, corners and type, from your own stylesheet.",
            "The words on every screen, in English, German and Italian.",
            "The steps, their fields and their order, as a flow file in your repo.",
          ],
          zitadel: [
            "Checking every password and passkey, on its server.",
            "Deciding the next step, and stopping bot sign-ups with a proof of work and a rate limit.",
            "The session and the token your app gets at the end.",
          ],
        },
        hood: HOODS["embedded-login"],
        docs: {
          title: "Customize the login design",
          href: "/docs/guides/customize-design",
        },
        questions: [
          {
            question: "Which frameworks does it work with?",
            answer:
              "Next.js, Nuxt, React, Vue, Angular, Svelte, Solid and Qwik, and app frameworks such as SvelteKit and TanStack Start.",
          },
        ],
      }}
    />
  );
}
