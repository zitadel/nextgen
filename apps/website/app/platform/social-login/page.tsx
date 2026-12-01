import { FeaturePicturePage, featureMetadata } from "../../feature-story";
import { MappingFrame } from "../../mapping-frame";
import { departmentRuns } from "../../showcase/runs";

export const metadata = featureMetadata("social-login");

// The page is about what a provider knows landing in your own fields. Its
// picture, straight under the title, is a recorded first sign-in through the
// made-up Acme ID, editable (mapping-frame.tsx): what the provider sends,
// the field each claim fills, and the user that comes of it, every edit
// worked out by the docs' rules (showcase/acme-mapping.ts). The run in the
// fold is the recorded one (showcase/runs.ts): the department property added
// and mapped, dry-run and deployed. The asks are what the docs say works
// today (apps/docs/content/docs/guides/social-sign-in.mdx): a custom OpenID
// Connect provider, its secret stored on the project; Google by name. Coming
// next is the roadmap's (choose-version/features.ts).
export default function SocialLoginPage() {
  return (
    <FeaturePicturePage
      slug="social-login"
      content={{
        label: "A first sign-in through a provider: what it sends, the fields it fills, the user",
        picture: <MappingFrame runs={departmentRuns} />,
        asks: [
          {
            ask: "Add sign-in with our own OpenID Connect provider.",
            outcome:
              "Its button joins sign-in under the name you choose, and its client secret is stored on the project, never in a file.",
          },
          {
            ask: "Let people sign in with Google.",
            outcome:
              "Sign-in and sign-up show Continue with Google once you deploy, and a first sign-in creates the account.",
          },
        ],
        next: [
          "Ready-made GitHub, GitLab, Microsoft and Apple providers.",
          "Plain OAuth 2.0 providers.",
          "SAML identity providers.",
        ],
        docs: {
          title: "Add social sign-in",
          href: "/docs/guides/social-sign-in",
        },
      }}
    />
  );
}
