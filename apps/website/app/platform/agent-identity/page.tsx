import { AssistantPicture } from "../../feature-pictures";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { links } from "../../links";
import { assistantRun } from "../../showcase/runs";

export const metadata = featureMetadata("agent-identity");

// This recording proves application registration. Agent principals and a
// delegation chain have separate lifecycle requirements.
export default function AgentIdentityPage() {
  return (
    <FeatureStoryPage
      slug="agent-identity"
      content={{
        story: {
          title: "Register the support assistant separately from your web app.",
          ask: "Register our support assistant as its own app.",
          result:
            "Zitadel returned a client ID for the assistant and a secret shown only at creation. That gives the integration its own OAuth client. A client registration alone grants no access to customer records.",
          runs: [assistantRun],
          picture: <AssistantPicture />,
          link: {
            href: links.connectAgent,
            label: "Using an agent to manage Zitadel? Connect it to your project",
          },
        },
        next: [
          "Give an agent its own principal so it can authenticate as itself.",
          "Record which user delegated a task and which agent acted on their behalf.",
        ],
        docs: {
          title: "Applications API",
          href: "/docs/reference/api/applications",
        },
      }}
    />
  );
}
