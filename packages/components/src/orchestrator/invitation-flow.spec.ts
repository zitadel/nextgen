import type { CreateFlow201 } from "@zitadel/api/generated/model";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { maybeAutoRedeemInvitation, syncInvitationToken } from "./invitation-flow.js";
import {
  clearLoginInvitationToken,
  INVITATION_FIELD,
  readLoginInvitationToken,
} from "./invitation-token.js";

beforeEach(() => {
  window.sessionStorage.clear();
  clearLoginInvitationToken();
});

afterEach(() => {
  clearLoginInvitationToken();
  vi.restoreAllMocks();
});

function inviteWire(error?: string): CreateFlow201 {
  return {
    id: "flow_invite",
    session_id: "sess_invite",
    session_token: "st_invite",
    step: {
      name: "invite",
      purpose: "invite",
      texts: { title_key: "invite.title" },
      fields: [
        {
          name: INVITATION_FIELD,
          type: "hidden",
          text_key: "invite.field.invitation",
          required: true,
        },
      ],
      actions: [
        { name: "submit", kind: "submit", text_key: "invite.action.continue", primary: true },
      ],
      gates: {},
      ...(error ? { error } : {}),
    },
    branding: {},
  };
}

describe("syncInvitationToken", () => {
  it("returns the stored token when redeem is due and does not clear it", () => {
    window.sessionStorage.setItem("zitadel.login.invitation_token", "tok_good");
    expect(syncInvitationToken(inviteWire(), "invite")).toEqual({ token: "tok_good" });
    expect(readLoginInvitationToken()).toBe("tok_good");
  });

  it("clears a permanently refused token", () => {
    window.sessionStorage.setItem("zitadel.login.invitation_token", "tok_bad");
    expect(syncInvitationToken(inviteWire("error.invalid_invitation"), "invite")).toEqual({});
    expect(readLoginInvitationToken()).toBeUndefined();
  });

  it("clears the token once the invitation field is gone", () => {
    window.sessionStorage.setItem("zitadel.login.invitation_token", "tok_good");
    const wire = inviteWire();
    wire.step.fields = [];
    expect(syncInvitationToken(wire, "invite")).toEqual({});
    expect(readLoginInvitationToken()).toBeUndefined();
  });
});

describe("maybeAutoRedeemInvitation", () => {
  it("seeds the field once and submits the primary action", async () => {
    window.sessionStorage.setItem("zitadel.login.invitation_token", "tok_good");
    const applyInvitationField = vi.fn();
    const submit = vi.fn(async () => undefined);

    const claimSubmission = vi.fn();
    const started = await maybeAutoRedeemInvitation({
      preview: "",
      loading: false,
      alreadySubmitted: false,
      response: inviteWire(),
      purpose: "invite",
      findPrimaryAction: () => "submit",
      applyInvitationField,
      claimSubmission,
      submit,
    });

    expect(started).toBe(true);
    expect(applyInvitationField).toHaveBeenCalledWith("tok_good");
    expect(claimSubmission).toHaveBeenCalledOnce();
    expect(claimSubmission.mock.invocationCallOrder[0]).toBeLessThan(
      submit.mock.invocationCallOrder[0]!,
    );
    expect(submit).toHaveBeenCalledWith("submit");
  });

  it("does not redeem twice when alreadySubmitted", async () => {
    window.sessionStorage.setItem("zitadel.login.invitation_token", "tok_good");
    const submit = vi.fn(async () => undefined);
    const claimSubmission = vi.fn();

    const started = await maybeAutoRedeemInvitation({
      preview: "",
      loading: false,
      alreadySubmitted: true,
      response: inviteWire(),
      purpose: "invite",
      findPrimaryAction: () => "submit",
      applyInvitationField: vi.fn(),
      claimSubmission,
      submit,
    });

    expect(started).toBe(false);
    expect(claimSubmission).not.toHaveBeenCalled();
    expect(submit).not.toHaveBeenCalled();
  });
});
