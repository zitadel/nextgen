import { BrandFrame } from "../../brand-frame";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";

export const metadata = featureMetadata("embedded-login");

// The story is the step after the front page's first, which links here: the
// login's look set in the app's own stylesheet with its --zl-* tokens
// (apps/docs/content/docs/guides/customize-design.mdx). No CLI command makes
// that change, so the story names the file, app/globals.css, where a command
// would show, and has no recorded run; its picture is the stylesheet and the
// login, live. The asks are what the docs say works today: the identifier
// step asking for the password too (guides/edit-login-flow.mdx), and a text
// changed through the login's `locales`, English only
// (guides/customize-copy.mdx).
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
            ask: "Ask for email and password on one screen.",
            outcome:
              "Sign-in asks for both on one screen and signs people straight in, once you deploy.",
          },
          {
            ask: "Say “Welcome back” instead of “Sign in”.",
            outcome:
              "The sign-in title reads “Welcome back” in English. German and Italian keep theirs until you change them too.",
          },
        ],
        points: [
          "Login, sign-up and profile pages that setup writes into your app, yours to change.",
          "Your brand through the login's design tokens, in your own stylesheet.",
          "A login flow you edit as a file: its steps, what each asks for, where each leads.",
        ],
        hood: HOODS["embedded-login"],
        docs: {
          title: "Customize the login design",
          line: "The guide in the docs: the design tokens, the CSS parts, and light and dark.",
          href: "/docs/guides/customize-design",
        },
        questions: [
          {
            question: "Which frameworks does it work with?",
            answer:
              "Next.js, Nuxt, React, Vue, Angular, Svelte, Solid and Qwik, and app frameworks such as SvelteKit and TanStack Start.",
          },
          {
            question: "Can I change the text on the screens?",
            answer: "Yes. Every text is yours to change, in English, German and Italian.",
          },
          {
            question: "Do I write the screens myself?",
            answer: "No. Setup writes them into your app, and you change only what you want to.",
          },
        ],
      }}
    />
  );
}
