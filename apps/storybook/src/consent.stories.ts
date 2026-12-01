import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html, nothing } from "lit";

import "@zitadel/components/atoms";

interface ConsentArgs {
  client: string;
  redirectHost: string;
  resource: string;
  scopes: "several" | "one" | "none";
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
 * One controls-driven story: the states are the `resource` text (empty leaves
 * its row out) and the `scopes` knob.
 */
const meta: Meta<ConsentArgs> = {
  title: "Atoms/Consent",
  tags: ["autodocs"],
  args: {
    client: "Acme Reports",
    redirectHost: "reports.acme.example",
    resource: "https://zitadel.example/api/v1/mcp",
    scopes: "several",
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
  },
  // The summary spans its container; give it a card's content width.
  decorators: [(story) => html`<div style="width: 336px">${story()}</div>`],
};

export default meta;
type Story = StoryObj<ConsentArgs>;

export const Default: Story = {
  render: ({ client, redirectHost, resource, scopes }) => html`
    <zl-consent
      client=${client}
      redirect-host=${redirectHost}
      resource=${resource || nothing}
      scopes=${JSON.stringify(SCOPES[scopes])}
    ></zl-consent>
  `,
};
