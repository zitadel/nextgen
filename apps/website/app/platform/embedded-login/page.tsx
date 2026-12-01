import { featureMetadata, FeatureFrame } from "../../feature-story";
import { LoginOwnershipFrame } from "../../login-ownership-frame";

export const metadata = featureMetadata("embedded-login");

// You own the experience, Zitadel owns the security: start with the login
// Zitadel maintains, and take over only as much as you need. The picture
// (login-ownership-frame.tsx) is one login under four tabs, from the look
// (the app's stylesheet, apps/docs/content/docs/guides/customize-design.mdx)
// and the words (`locales`, guides/customize-copy.mdx) to the flow
// (guides/edit-login-flow.mdx, the passkey-first preset) and the whole
// template (`branding eject`, packages/config/defaults/README-branding.md),
// each flow and design deployed in the recorded run (showcase/runs.ts);
// beside it the server's events of a recorded sign-in through setup's flow.
export default function EmbeddedLoginPage() {
  return (
    <FeatureFrame
      slug="embedded-login"
      line="Start with the login Zitadel maintains, and take over only as much as you need."
      docs={{ title: "Customize the login design", href: "/docs/guides/customize-design" }}
    >
      <section
        aria-label="The login in your app"
        className="overflow-x-clip px-6 pt-4 pb-12 md:pb-16"
      >
        <div className="mx-auto max-w-6xl">
          <LoginOwnershipFrame />
        </div>
      </section>
    </FeatureFrame>
  );
}
