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
// default (packages/config/defaults/README-flows.md).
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
        hood: HOODS["embedded-login"],
        docs: {
          title: "Customize the login design",
          href: "/docs/guides/customize-design",
        },
      }}
    />
  );
}
