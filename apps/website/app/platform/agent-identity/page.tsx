import { AssistantPicture } from "../../feature-pictures";
import { FeatureStoryPage, featureMetadata } from "../../feature-story";
import { HOODS } from "../../hoods";
import { assistantRun } from "../../showcase/runs";

export const metadata = featureMetadata("agent-identity");

// The agents you ship, not the coding agent that runs Zitadel for you. What
// ships is an agent registered as an application with its own confidential
// client (`publishApplication`, apps/api/api/openapi/endpoints/applications;
// the client in packages/config/meta-schemas/application.json on main): the
// story is that call, recorded (showcase/runs.ts), with its secret cut. An
// agent signing in as itself, consent and a delegation are not built, and no
// event names an agent as its actor (nothing writes `actor_type: agent`), so
// none of that is claimed, and no ask: nothing more works today. Coming next
// is the founder's (consent) and the roadmap's (choose-version/features.ts:
// agent identities, token exchange and delegation).
export default function AgentIdentityPage() {
  return (
    <FeatureStoryPage
      slug="agent-identity"
      content={{
        story: {
          title: "The assistant in your product needs an identity of its own.",
          ask: "Register our support assistant as its own app.",
          result:
            "Your support assistant is an app of its own now, with a client ID apart from your app's. Its secret came back once and isn't shown.",
          runs: [assistantRun],
          picture: <AssistantPicture />,
        },
        points: [
          "Each agent you ship can be an app of its own, apart from your app.",
          "Its own client ID, which never changes once it's set.",
          "A secret Zitadel generates and returns once, keeping only its hash.",
        ],
        hood: HOODS["agent-identity"],
        next: [
          "Your users agree before an agent acts for them.",
          "Agents as principals, with their own identity and lifecycle.",
          "Agents acting for your users, with the delegation chain.",
        ],
        docs: {
          title: "Applications API",
          line: "The reference in the docs: register an app with its clients, and read it back.",
          href: "/docs/reference/api/applications",
        },
        questions: [
          {
            question: "Is this about my coding agent?",
            answer:
              "No. Your coding agent runs Zitadel for you with the CLI. This page is about the agents you build into your product.",
          },
          {
            question: "How does an agent I ship get its identity today?",
            answer:
              "As an app with its own OAuth client, registered through the API. Its client ID is its own, and its secret comes back once.",
          },
          {
            question: "Can it act for a user, with their consent?",
            answer:
              "Not yet. Asking your users to agree before an agent acts for them is coming next.",
          },
        ],
      }}
    />
  );
}
