import type { Meta, StoryObj } from "@storybook/web-components-vite";
import { html, nothing } from "lit";

import "@zitadel/components/atoms";

interface CodeArgs {
  label: string;
  help: string;
  digits: number;
  value: string;
  required: boolean;
  disabled: boolean;
  invalid: boolean;
  error: string;
  /** Text of the resend link; empty hides it. */
  resendLabel: string;
  /** Text while the resend link waits; `{seconds}` is replaced. */
  resendWaitLabel: string;
  /** Seconds before the resend link turns on. */
  resendAfter: number;
}

/**
 * One-time code atom (`<zl-code>`): the box for an email code or an
 * authenticator (TOTP) code, with a resend link that counts down.
 *
 * ONE controls-driven story: digits, value, validity, required, disabled and
 * the resend countdown are knobs — there are no per-state stories. Input
 * filtering, form value and the resend event are proven by
 * `zl-code.spec.ts` / `zl-code.browser.spec.ts` in `packages/components`.
 */
const meta: Meta<CodeArgs> = {
  title: "Atoms/Code",
  tags: ["autodocs"],
  args: {
    label: "Code",
    help: "We sent a code to your email address.",
    digits: 6,
    value: "",
    required: true,
    disabled: false,
    invalid: false,
    error: "",
    resendLabel: "Send a new code",
    resendWaitLabel: "New code in {seconds} s",
    resendAfter: 30,
  },
  argTypes: {
    label: { control: "text" },
    help: { control: "text" },
    digits: { control: { type: "number", min: 4, max: 10, step: 1 } },
    value: { control: "text" },
    required: { control: "boolean" },
    disabled: { control: "boolean" },
    invalid: { control: "boolean" },
    error: { control: "text", description: "Inline error message (forces the invalid treatment)." },
    resendLabel: { control: "text", description: "Resend link text; empty hides the link." },
    resendWaitLabel: { control: "text", description: "Countdown text; `{seconds}` is replaced." },
    resendAfter: {
      control: { type: "number", min: 0, max: 120, step: 1 },
      description: "Seconds before the resend link turns on (0 = at once).",
    },
  },
};

export default meta;
type Story = StoryObj<CodeArgs>;

// No `play`: typing, Enter and resend belong to the zl-code specs.
export const Default: Story = {
  render: ({
    label,
    help,
    digits,
    value,
    required,
    disabled,
    invalid,
    error,
    resendLabel,
    resendWaitLabel,
    resendAfter,
  }) => html`
    <zl-code
      name="code"
      action="check"
      label=${label}
      help=${help || nothing}
      digits=${digits}
      .value=${value}
      ?required=${required}
      ?disabled=${disabled}
      ?invalid=${invalid}
      error=${error || nothing}
      resend-label=${resendLabel || nothing}
      resend-wait-label=${resendWaitLabel || nothing}
      resend-after=${resendAfter}
    ></zl-code>
  `,
};
