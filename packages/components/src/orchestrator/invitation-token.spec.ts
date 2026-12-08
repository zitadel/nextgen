import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  captureLoginInvitationToken,
  clearLoginInvitationToken,
  INVITATION_FIELD,
  readLoginInvitationToken,
} from "./invitation-token.js";

function page(pathname: string, search: string, hash: string) {
  return { pathname, search, hash };
}

function history() {
  return { state: { key: "k" }, replaceState: vi.fn() };
}

beforeEach(() => {
  vi.restoreAllMocks();
  window.sessionStorage.clear();
  clearLoginInvitationToken();
});

describe("INVITATION_FIELD", () => {
  it("is the reserved wire field the invite redeem step collects", () => {
    expect(INVITATION_FIELD).toBe("x-auth-methods#invitation");
  });
});

describe("captureLoginInvitationToken", () => {
  it("moves the token into storage and drops the fragment", () => {
    const h = history();
    expect(
      captureLoginInvitationToken(page("/login", "?purpose=invite", "#token=tok_1"), h),
    ).toBe(true);
    expect(readLoginInvitationToken()).toBe("tok_1");
    expect(h.replaceState).toHaveBeenCalledWith({ key: "k" }, "", "/login?purpose=invite");
  });

  it("keeps other query parameters with purpose=invite", () => {
    const h = history();
    captureLoginInvitationToken(
      page("/login", "?purpose=invite&utm_source=mail", "#token=tok_1"),
      h,
    );
    expect(h.replaceState).toHaveBeenCalledWith(
      { key: "k" },
      "",
      "/login?purpose=invite&utm_source=mail",
    );
  });

  it("leaves a fragment alone when purpose is not invite", () => {
    const h = history();
    expect(captureLoginInvitationToken(page("/login", "?purpose=login", "#token=tok_1"), h)).toBe(
      false,
    );
    expect(readLoginInvitationToken()).toBeUndefined();
    expect(h.replaceState).not.toHaveBeenCalled();
  });

  it("leaves a fragment alone when the query has no purpose", () => {
    const h = history();
    expect(captureLoginInvitationToken(page("/login", "", "#token=tok_1"), h)).toBe(false);
    expect(readLoginInvitationToken()).toBeUndefined();
    expect(h.replaceState).not.toHaveBeenCalled();
  });

  it("keeps a stored token when the page is reopened without one", () => {
    captureLoginInvitationToken(page("/login", "?purpose=invite", "#token=tok_1"), history());
    const h = history();
    captureLoginInvitationToken(page("/login", "?purpose=invite", ""), h);
    expect(readLoginInvitationToken()).toBe("tok_1");
    expect(h.replaceState).not.toHaveBeenCalled();
  });

  it("takes the newer link's token", () => {
    captureLoginInvitationToken(page("/login", "?purpose=invite", "#token=tok_1"), history());
    captureLoginInvitationToken(page("/login", "?purpose=invite", "#token=tok_2"), history());
    expect(readLoginInvitationToken()).toBe("tok_2");
  });

  it("keeps the token in memory when sessionStorage throws", () => {
    const h = history();
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("QuotaExceededError");
    });
    expect(
      captureLoginInvitationToken(page("/login", "?purpose=invite", "#token=tok_mem"), h),
    ).toBe(true);
    expect(readLoginInvitationToken()).toBe("tok_mem");
    expect(h.replaceState).toHaveBeenCalledWith({ key: "k" }, "", "/login?purpose=invite");
  });

  it("prefers the memory token over a stale stored value after a failed overwrite", () => {
    window.sessionStorage.setItem("zitadel.login.invitation_token", "tok_old");
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("QuotaExceededError");
    });
    captureLoginInvitationToken(page("/login", "?purpose=invite", "#token=tok_new"), history());
    expect(readLoginInvitationToken()).toBe("tok_new");
  });

  it("leaves the fragment when a reload follows and storage failed", () => {
    const h = history();
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("QuotaExceededError");
    });
    expect(
      captureLoginInvitationToken(page("/login", "?purpose=invite", "#token=tok_reload"), h, {
        reloadFollows: true,
      }),
    ).toBe(true);
    expect(readLoginInvitationToken()).toBe("tok_reload");
    expect(h.replaceState).not.toHaveBeenCalled();
  });
});

describe("clearLoginInvitationToken", () => {
  it("forgets the token", () => {
    captureLoginInvitationToken(page("/login", "?purpose=invite", "#token=tok_1"), history());
    clearLoginInvitationToken();
    expect(readLoginInvitationToken()).toBeUndefined();
  });

  it("forgets a memory-only token", () => {
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("QuotaExceededError");
    });
    captureLoginInvitationToken(page("/login", "?purpose=invite", "#token=tok_mem"), history());
    clearLoginInvitationToken();
    expect(readLoginInvitationToken()).toBeUndefined();
  });
});
