import { OAuthSwitchPicture } from "../../feature-pictures";
import { FeatureSection, Points, SplitSection } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";

export const metadata = featureMetadata("oauth-server");

// The recording shows enabling the issuer. Its current protocol is documented
// in the enable-oauth guide and the server's OAuth metadata and token handlers.
export default function OAuthServerPage() {
  return (
    <FeatureFrame
      slug="oauth-server"
      docs={{
        title: "Turn on the OAuth authorization server",
        href: "https://preview.zitadel.com/docs/guides/enable-oauth",
      }}
      wide
    >
      <SplitSection
        id="switch"
        title="Let another app request access."
        line="A dashboard can send a user to your app to authorize access. Enable OAuth on your server and deploy the project setting to serve the issuer on your primary origin."
        lead
      >
        <OAuthSwitchPicture />
      </SplitSection>

      <SplitSection
        id="address"
        title="Clients discover the issuer on your domain."
        line="Your SDK proxy serves the issuer metadata. The client sends the browser to the authorization endpoint and exchanges the returned code at the token endpoint using PKCE."
        flip
      >
        {HOODS["oauth-server"].artifact}
      </SplitSection>

      <FeatureSection id="clients" title="Give each integration its own client.">
        <Points
          items={[
            {
              lead: "Register a callback for each client.",
              line: "Keep each app’s client ID and allowed redirect URLs in its application definition. A confidential client keeps its secret on its server.",
            },
            {
              lead: "Keep a connection active.",
              line: "A client configured for refresh tokens can request offline access. Each refresh replaces the previous refresh token.",
            },
            {
              lead: "Choose the token your integration needs.",
              line: "The authorization code flow issues OAuth access tokens. Integrations that require an OpenID Connect ID token still need an OIDC provider.",
            },
          ]}
        />
      </FeatureSection>
    </FeatureFrame>
  );
}
