import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html, nothing } from "lit";

import "@zitadel/components/atoms";

interface ConsentArgs {
  client: string;
  redirectHost: string;
  resource: string;
  scopes: "several" | "one" | "none";
  documentHost: string;
  loopback: boolean;
}

const SCOPES: Record<ConsentArgs["scopes"], readonly string[]> = {
  several: ["Read users", "Read the project", "Change users"],
  one: ["Read users"],
  none: [],
};

/**
 * Consent atom (`<zl-consent>`): what an OAuth client asks the visitor to
 * allow, above the step's two answers. It shows the host the answer goes to
 * beside the client's name, since a client can take any name.
 *
 * One controls-driven story: the states are the `resource` and `documentHost`
 * texts (empty leaves the row out), the `scopes` knob and the `loopback`
 * warning.
 */
const meta: Meta<ConsentArgs> = {
  title: "Atoms/Consent",
  tags: ["autodocs"],
  args: {
    client: "Acme Reports",
    redirectHost: "reports.acme.example",
    resource: "https://zitadel.example/api/v1/mcp",
    scopes: "several",
    documentHost: "",
    loopback: false,
  },
  argTypes: {
    client: { control: "text", description: "The client's name, as it calls itself." },
    redirectHost: { control: "text", description: "The host the answer goes to." },
    resource: {
      control: "text",
      description: "The API the token is for; empty leaves the row out.",
    },
    scopes: {
      control: "inline-radio",
      options: ["several", "one", "none"],
      description: "The lines of what is asked; none says so.",
    },
    documentHost: {
      control: "text",
      description:
        "For a client nobody registered: the host that serves the document it is known by.",
    },
    loopback: {
      control: "boolean",
      description: "Warn that the answer goes to a program on the visitor's own device.",
    },
  },
  // The summary spans its container; give it a card's content width.
  decorators: [(story) => html`<div style="width: 336px">${story()}</div>`],
};

export default meta;
type Story = StoryObj<ConsentArgs>;

export const Default: Story = {
  render: ({ client, redirectHost, resource, scopes, documentHost, loopback }) => html`
    <zl-consent
      client=${client}
      document-host=${documentHost || nothing}
      redirect-host=${redirectHost}
      loopback-warning=${
        loopback
          ? "This goes to a program on your device. Any program on it can use this app's name, so allow it only if you started this sign-in yourself."
          : nothing
      }
      resource=${resource || nothing}
      scopes=${JSON.stringify(SCOPES[scopes])}
    ></zl-consent>
  `,
};
