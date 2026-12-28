import { ZitadelProjectId } from "../../src/identifier/identifier.ts";
import { ZitadelSecret } from "../../src/credential/credential.ts";
import {
  ZitadelAccessToken,
  ZitadelIdToken,
  ZitadelRefreshToken,
} from "../../src/credential/credential.ts";
import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelSealer } from "../../src/credential/credential.ts";
import { ZitadelMemoryStore, ZitadelStoredSession } from "../../src/session/sources.ts";
import { fakeUser } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";

async function setup() {
  const issuer = await ZitadelFakeIssuer.create();
  const store = new ZitadelMemoryStore();
  const config = issuer.config();
  const source = new ZitadelStoredSession({
    store,
    sealer: new ZitadelSealer(config.secrets ?? []),
    lifetime: { idleSeconds: 3600, maxSeconds: 86_400 },
    clock: issuer.clock,
  });
  const auth = new ZitadelAuth(config, {
    fetch: issuer.fetch,
    clock: issuer.clock,
    sessionSource: source,
  });
  const session = fakeUser({
    clock: issuer.clock,
    serverSessionId: "server-session-1" as never,
    tokens: {
      accessToken: ZitadelAccessToken.from("fake-access-token"),
      idToken: ZitadelIdToken.from("id-token"),
      scopes: [],
    } as never,
  });
  const cookie = (await source.save(session))[0]?.split(";")[0] as string;
  const request = new Request("https://app.example.com/logout", { headers: { cookie } });
  const post = async (
    claims: Record<string, unknown>,
    type = "JWT",
    header: Record<string, unknown> = { typ: type },
  ) => {
    const token = await issuer.token(
      {
        aud: issuer.clientId,
        sid: "server-session-1",
        jti: "1",
        events: { "http://schemas.openid.net/event/backchannel-logout": {} },
        ...claims,
      },
      header,
    );
    return auth.logout.backChannel().receive(
      new Request("https://app.example.com/auth/backchannel-logout", {
        method: "POST",
        body: new URLSearchParams({ logout_token: token }),
      }),
    );
  };
  return { issuer, store, auth, session, request, post };
}

const logoutEvent = "http://schemas.openid.net/event/backchannel-logout";

const file = {
  cases: [
    {
      name: "by session",
      token:
        "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImEiLCJzaWQiOiJzMSJ9.RTHbjq1B0HPReio4ytoRDGGOvxSskpwvefxOPUe44wf93agdRN5BbglCvmjAtpdb8QsCKPUQNskZCnu2ItbscFOVdCH02umnfm9ZoAEbllIudvu2X8lGuFVkBSwVz79U4v7vR5tkU8nVNLzJ1IV-AKivUXpciQSyqC18ZLMRjxdCWK10eZDYWRdGlZuAuuaGnUu1-1PGsgr2IsgvSTuDHeKXAxtl03UN1-OlKopm44x9KeWftFrElHU7sm89AgvWCNSJVtKxC6dXfy_VMXht2otIprCMS6QfcBaWrqT6rD61LxpFppBSvg73yo4H-vo0kQtbN8rCjPWHG_g6a9Fcdw",
      accepted: true,
    },
    {
      name: "by user, type JWT",
      token:
        "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImIiLCJzdWIiOiJhZGEifQ.V4JmqHmeQjh6W7QMCZinsSqsZYUyc9JV2-zXTMg3_L7hXZ2aUQBFTuDVGpg3LrcymHTe1Gy7sZIU5DShNZe-fgoe18WPzuN0Yv500b9hqRUF2zfEfJaSukYi_N_7lmM8y-vO0mMP_zEgi0NKJTYAkRoHSJyBR_85GB3fD9QR49p5DE7ZBJivgC-4zDosYumeQs87lkDxr0a--50j2q84pegTNGua2NAhykXBxJo30bcukso9GBOfKyVw9_vFGiuwuIvdUebre6dp4RWzYHO8jkRtOkJECiRJVnkUbYOcQSf9FAgzG3z_43DAurEqn5sSYDtsVf663Z2IkDQS8wRC3A",
      accepted: true,
    },
    {
      name: "no event",
      token:
        "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiYyIsInNpZCI6InMxIn0.aIxmOMgTq5K0VCozfLBe-OkgkNPXrkPASl0nY9vlZ9gu5-Zx9cOVYuOfQeoCR7ylpkX2SE0EV4yTO-ZmPzwqSscnbuK0iVCoOTcAkyOBnTP5cinIBm8UXYVerOOEoeSXliiLMsV6EYZ5wVUynS1Ok2Z-dNGRSiAeIbATQDmiUTUkvxbbGP3hwxCGMTXCGsnlblRGiwNT1aQp1mC55XVKY9-2eR3_t-Fkk16MFepx2S5MdbU2g7epY68irV91wyUvGBY3erwkI2TpzYWzU4l989CUoryAwxnoDPiVQSZ4-u5sBurwRHYvJr3obNuXsyoeSHl5vtaUpF7gaBA5rHWrhQ",
      accepted: false,
    },
    {
      name: "with nonce",
      token:
        "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImQiLCJub25jZSI6Im4iLCJzaWQiOiJzMSJ9.HyEJX9SCDq4yhPtsTIVOqoEWw-wa4EhU0EsKnYJCSuPupMqiUDNR0jXZyycG_c0rTt3apBI7LZ5K1obr9MxomWuITgn8rklsllWLmN5aIdIkMZjITmRi_5ExIRcEe4JqpyrXQUdGQMj5sipcPEBberqpm1wGnuZe54HR5K6yvxXxak4WUdBVHIRrWQt7QginuzvXzB_TMqq7S6Ftt6zIH8z9vCsYc1o9qSfu4EKPegeg9_23Hy2KO8SSMFysFKE_eNs-NKyptz57IsMeDHKf738DtaCIq6s_R8BaTB-aaDkxYev03ysOAHwta_EaJEMTXIMpHfKY6bebAOpXb013HQ",
      accepted: false,
    },
    {
      name: "wrong audience",
      token:
        "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJvdGhlciIsImV2ZW50cyI6eyJodHRwOi8vc2NoZW1hcy5vcGVuaWQubmV0L2V2ZW50L2JhY2tjaGFubmVsLWxvZ291dCI6e319LCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiZSIsInNpZCI6InMxIn0.I-Ghm7aR4kWidOUlIvJwydrViKGSpriCJfCiGZ1mVZo5nIdRUJ1rZg-u5BHcXhJH_Eya2NpYotKGyQHYB6Hztz7CYPH1eMMZUCWD3xzPLmzrcn3yLDV8wCVMdLb9QyTpuIn02YBqWUQjqdnCbAsIgjtgbWttFD77YFqiXJKTHXv2Ah2qO5bfIwsc-AoeIp9MfSuvWlGAhoys0yLQ47tMQ3wJDUXcHzfqtIldplAGfI3zy3kn7_FdN1oD51VlR5TgEkpiqDm4zry80Y6-WKbnPyYPHbVphfGtfIgBSmKZEjD1dwGTVI9USMtuU38eWlyngPC1kxj2103C0E4QwfLVXQ",
      accepted: false,
    },
    {
      name: "wrong issuer",
      token:
        "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImYiLCJzaWQiOiJzMSJ9.clydkLoJWL-_DEXBQZ_24AJS-KZFpi343EwmPogEQDXlBHtQdboGKQJ6slCu5xJq2WYU8_Q_X6E2eD4c92wkCezB6u85jCcYwSSwuic-ZYMF2YOmg_xAoK9kc0-YYNr6DuqYSi-MIBLnTBfWEAB458MsM1kjV3qWFJj31l4ZW8sw816-xUes_f_vO8ypOpCM-5MnKUe4GQEn_7MisN_cDk8w1gxSGLm3BLbxvksnDxOZFmGQ5sCoRTGlc3LY7J30Y7zx-n-t51nCgV-EtM6wIwJhVB8_lNa8sbSPONLt7qWgA8dtxYR1qefSmM0tziMMnDcnjS5iBdYxmCngbcT9vw",
      accepted: false,
    },
    {
      name: "expired",
      token:
        "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTYzMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImciLCJzaWQiOiJzMSJ9.L0C6TWhY5iGs2K8Catd3B6g6KBo5JIkbSeVLVJdDGZOGcqWOtpUFCKQ-bNMrSwoy_UijwLp0RxK8I1tiwul6daiRoDeEj8FPY016QUb3EOCy-7uonz4asq_JXLSsn5Q4Sabn05jrqmuayoI4cYYcwaweoCMrqz1bIQGr8MV8tJWBQ22M2oDGf1hglNmvOZj5IJroTmvDYwuvIwrSWsMq7GgNHppjeYrbTv7snAugq39f6eYOZG5nFRyyU5oEaGlZyACU4UVX-ryfZU1bdprbsMFOuboJ3y1V-5B3aIBnBC6lJArpnXa01EjeF94jDiFkCiZcLxsXgBuvOOsfWKAHJg",
      accepted: false,
    },
    {
      name: "no token ID",
      token:
        "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsInNpZCI6InMxIn0.Ze1XbfiZEBccodCc7BeGomAng0o4flLv-A9BhkSqxUFzgn6YTJfpC97wPydz9B95Nn4LUOGT0ZRyxQpRTpzEhrhF5DC-QzFsllTCCbNXd1BtZiVNXnmg6ksySF1jBWj22oFoFd01fOMGl6wRXC_wKhhFpES1ZBmrjto2oPc-TwPD6AoW0IG5mMYcErxGIo6VKYwU-sJfCgqI5tktR4Na3IoB0lqBn9zP42sxKDhUvQ85m0e6Wctpy3Sv5JGUYKDLfWqjEMsXMU5ObNHBGOwtc2Vb5gDQzyYicV-O8Z5CKgv-gmR4xYG1Og9ib1mBj4nqqUTT0XYspQu4CgXNtFRfpQ",
      accepted: false,
    },
    {
      name: "no user and no session",
      token:
        "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImgifQ.gvgS2FPIsW9-UywMx-E3ZaqE2ICGANOhMhHOh5BKPHNIdiqF7H1bwAl77od44LI8M-_dkBevWdRL5KKLBTKroVT6ciWnphdDNbdDJYNdFiQse02_O9J3BZ6Mq4sBWuvYpcinaeO8YPLB4dcWoF78lkpNdJCiKScV2sLxVFr9sEECij2lJqCgkfxdLAWvvXz_CcdWN1C1OschaBLYWHqNao-UXZeP1q38MXbz5jQlQ8Bck06Ea68lR04NrzLX5XxO16hRjVYV3av17SnUbh5wODcJ2Hq65dXOiZV-jkKApybjlJZTZZOBjKrAqmKpsum_pKjD2aFye96tgmwkMg0v3A",
      accepted: false,
    },
    {
      name: "access token type",
      token:
        "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImkiLCJzaWQiOiJzMSJ9.iCnt7jkTrk0Sgviat4SxU4Ewe2i7HxgjS5V53sYVcEwFMiUMbrOVLXeGdXwg-MSq9fCFQ8Qku08QydWeytMLWXSJyroKcJkl9ddMxkI7JrTY5AY16HFAEUwMSxShTkUsYE8IeYfpPCkiibE8MVEu-W5ufjoXIIFqWh1y2R8PAy0D1FZ5c15kYngK5LLNQZIjfH_i5Cw-z76UJ0e4W3wiVX5z0FflnzZshSy03DUyPqzDMEbB2ljJVwe56GC59ZvR9BaQBxb6vRdYTBEnBLZ_a-Qrh1NClfQk8MnC8BjlFHaIk0_iNkQGJzKtj6X70KHPwPoSDT7RAAWQKjERw_QFfg",
      accepted: false,
    },
    {
      name: "wrong key",
      token:
        "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImsiLCJzaWQiOiJzMSJ9.ClqV9bu5QwXiqGAWSrLWo9QEnyxF1ra8ZjF2ypd8Hdk2p4l58yjs95ZcFzxivwreQpcG8d3IlZyXlDDB1VMAwfRmM1Ykzg0iTnigtUbkEr_e5Za9uLUyjuVu6kHC3bTQD8pXUs4pFa9jlwLZEHUYaV52R-Z1Rvg0C-9qye-0yJdNSbbgRr5GqrwQ4mmaTRy8WBTRaCAj46k-UnIXnkTXJpedDm07zsVoFplBdt_9yV4krp3mGC3EilhsKc8APpvQUAdVzPlpgQ_K-RVkScU6j8Ju1GOofwEQY-dACr2WC8fzryGYRz-uyKbXQiLyElcz4Ks2evUfiq7JbuRxkbKqJQ",
      accepted: false,
    },
  ],
  clientId: "app",
  issuer: "https://zitadel.example.com",
  jwks: {
    keys: [
      {
        use: "sig",
        kty: "RSA",
        kid: "rsa-1",
        alg: "RS256",
        n: "nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXXrJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5IyfcdeHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q",
        e: "AQAB",
      },
    ],
  },
  now: 1800000000,
} as {
  issuer: string;
  clientId: string;
  now: number;
  jwks: unknown;
  cases: { name: string; token: string; accepted: boolean }[];
};

describe("StartAndFinish", () => {
  it("keeps the internal parts out of the public module", async () => {
    const found = Object.keys(await import("../../src/logout/index.ts"));
    for (const name of ["ZitadelBackChannelReceiver"]) {
      expect(found).not.toContain(name);
    }
  });
  it("clears the cookie also when the metadata cannot be read", async () => {
    const { auth, issuer, request } = await setup();
    issuer.answers.set(
      "/.well-known/openid-configuration",
      () => new Response(null, { status: 500 }),
    );
    const redirect = await auth.logout.start(request, { returnTo: "/bye" });
    expect(redirect.location).toBe("/bye");
    expect(redirect.cookies[0]).toContain("Max-Age=0");
  });

  it("ends the session and sends the user to the server", async () => {
    const { auth, store, session, request } = await setup();
    const redirect = await auth.logout.start(request, { returnTo: "/bye" });
    const location = new URL(redirect.location);
    expect(location.pathname).toBe("/logout");
    expect(location.searchParams.get("post_logout_redirect_uri")).toBe(
      "https://app.example.com/auth/logout/callback",
    );
    await expect(store.read(session.id)).resolves.toBeUndefined();
    expect(redirect.cookies[0]).toContain("Max-Age=0");

    const state = location.searchParams.get("state") as string;
    const cookie = redirect.cookies[1]?.split(";")[0] as string;
    const back = new Request(`https://app.example.com/auth/logout/callback?state=${state}`, {
      headers: { cookie },
    });
    await expect(auth.logout.finish(back)).resolves.toMatchObject({ location: "/bye" });
  });

  it("keeps a dot in the return address", async () => {
    const { auth, request } = await setup();
    const redirect = await auth.logout.start(request, { returnTo: "/bye.html" });
    const state = new URL(redirect.location).searchParams.get("state") as string;
    const cookie = redirect.cookies[1]?.split(";")[0] as string;
    const back = new Request(`https://app.example.com/auth/logout/callback?state=${state}`, {
      headers: { cookie },
    });
    await expect(auth.logout.finish(back)).resolves.toMatchObject({ location: "/bye.html" });
  });

  it("refuses a return with a wrong state", async () => {
    const { auth } = await setup();
    const back = new Request("https://app.example.com/auth/logout/callback?state=x");
    await expect(auth.logout.finish(back)).rejects.toMatchObject({ code: "callback_invalid" });
  });

  it.each([
    ["shorter", (state: string) => state.slice(1)],
    ["longer", (state: string) => `${state}x`],
    ["in another case", (state: string) => state.toUpperCase()],
  ])("refuses a state that is %s", async (_name, change) => {
    const { auth, request } = await setup();
    const redirect = await auth.logout.start(request);
    const state = new URL(redirect.location).searchParams.get("state") as string;
    const cookie = redirect.cookies[1]?.split(";")[0] as string;
    const back = new Request(
      `https://app.example.com/auth/logout/callback?state=${change(state)}`,
      { headers: { cookie } },
    );
    await expect(auth.logout.finish(back)).rejects.toMatchObject({ code: "callback_invalid" });
  });

  it("is refused when the application did not seal it", async () => {
    const { auth } = await setup();
    const back = new Request("https://app.example.com/auth/logout/callback?state=x", {
      headers: { cookie: "__Host-zitadel-logout=x./bye" },
    });
    await expect(auth.logout.finish(back)).rejects.toMatchObject({ code: "callback_invalid" });
  });

  it("sends the ID token and cancels the refresh token", async () => {
    const { auth, issuer, request } = await setup();
    const redirect = await auth.logout.start(request, { revokeTokens: true });
    expect(new URL(redirect.location).searchParams.get("id_token_hint")).toBe("id-token");
    expect(issuer.requests.some((one) => one.url.pathname === "/revoke")).toBe(true);
  });
});

describe("RevocationSkipsAResourceWithoutAToken", () => {
  it("ends the local session also when a token cannot be cancelled", async () => {
    const { auth, issuer, store, session, request } = await setup();
    issuer.answers.set("/revoke", () => new Response(null, { status: 500 }));
    await auth.logout.start(request, { revokeTokens: true });
    await expect(store.read(session.id)).resolves.toBeUndefined();
  });

  it("cancels the tokens of each resource and skips one without a token", async () => {
    const { auth, issuer, store, session, request } = await setup();
    const stored = new ZitadelStoredSession({
      store,
      sealer: new ZitadelSealer(issuer.config().secrets ?? []),
      lifetime: { idleSeconds: 3600, maxSeconds: 86_400 },
      clock: issuer.clock,
    });
    await stored.save(
      session.with({
        tokens: { ...session.tokens, refreshToken: ZitadelRefreshToken.from("refresh") },
        requestedResources: new Map([["https://payroll.example.com" as never, undefined]]),
        resourceTokens: new Map([
          [
            "https://orders.example.com" as never,
            { accessToken: ZitadelAccessToken.from("orders-token"), scopes: [] },
          ],
        ]),
      }),
    );
    await auth.logout.start(request, { revokeTokens: true });
    const revoked = issuer.requests.filter((one) => one.url.pathname === "/revoke");
    expect(revoked.map((one) => one.body.get("token"))).toEqual([
      "refresh",
      "fake-access-token",
      "orders-token",
    ]);
  });
});

describe("StartWithoutSessionAndForeignReturn", () => {
  it("goes to the return page without a session", async () => {
    const { auth } = await setup();
    const redirect = await auth.logout.start(new Request("https://app.example.com/"), {
      returnTo: "/bye",
    });
    expect(redirect).toMatchObject({ location: "/bye", cookies: [] });
  });

  it("does not return to a foreign address", async () => {
    const { auth } = await setup();
    const redirect = await auth.logout.start(new Request("https://app.example.com/"), {
      returnTo: "https://evil.example.com",
    });
    expect(redirect.location).toBe("/");
  });
});

describe("BackChannel", () => {
  it.each(["JWT", "logout+jwt"])("ends the sessions for a token of type %s", async (type) => {
    const { post, store, session } = await setup();
    await expect(post({}, type)).resolves.toMatchObject({ status: 200 });
    await expect(store.read(session.id)).resolves.toBeUndefined();
  });

  it.each([
    ["a nonce", { nonce: "n" }],
    ["no event", { events: {} }],
    ["an event that is no object", { events: { [logoutEvent]: "yes" } }],
    ["an event that is a list", { events: { [logoutEvent]: [] } }],
    ["no jti", { jti: undefined }],
    ["no subject or session", { sid: undefined, sub: undefined }],
    ["another audience", { aud: "x" }],
  ])("refuses a token with %s", async (_name, claims) => {
    const { post, store, session } = await setup();
    await expect(post(claims)).resolves.toMatchObject({ status: 400 });
    await expect(store.read(session.id)).resolves.toBeDefined();
  });

  it.each([
    ["no type", { typ: undefined }, 200],
    ["a type in another case", { typ: "Logout+JWT" }, 200],
    ["a type that is no text", { typ: 5 }, 400],
    ["another type", { typ: "at+jwt" }, 400],
  ])("answers a token with %s", async (_name, header, status) => {
    const { post } = await setup();
    await expect(post({}, "JWT", header)).resolves.toMatchObject({ status });
  });

  it("accepts only one of two equal messages at the same moment", async () => {
    const { post } = await setup();
    const answers = await Promise.all([post({}), post({})]);
    expect(answers.map((answer) => answer.status).sort()).toEqual([200, 400]);
  });

  it("accepts the same message again after a failed delete", async () => {
    const { post, store, session } = await setup();
    vi.spyOn(store, "deleteByServerSession").mockRejectedValueOnce(new Error("down"));
    await expect(post({})).resolves.toMatchObject({ status: 503 });
    await expect(post({})).resolves.toMatchObject({ status: 200 });
    await expect(store.read(session.id)).resolves.toBeUndefined();
  });

  it("refuses a repeated message and another method", async () => {
    const { post, auth } = await setup();
    await post({});
    await expect(post({})).resolves.toMatchObject({ status: 400 });
    const get = new Request("https://app.example.com/auth/backchannel-logout");
    await expect(auth.logout.backChannel().receive(get)).resolves.toMatchObject({ status: 405 });
  });

  it("marks a logout message under the shared replay key", async () => {
    const { post, auth } = await setup();
    const add = vi.spyOn(auth.services.cache, "addIfAbsent");
    await post({});
    expect(add).toHaveBeenCalledWith(
      expect.stringMatching(/^zitadel:replay:logout:[\w-]{43}$/),
      expect.any(Number),
    );
  });

  it("refuses text that is no token", async () => {
    const { auth } = await setup();
    const request = new Request("https://app.example.com/auth/backchannel-logout", {
      method: "POST",
      body: new URLSearchParams({ logout_token: "nonsense" }),
    });
    await expect(auth.logout.backChannel().receive(request)).resolves.toMatchObject({
      status: 400,
    });
  });

  it("refuses a body of more than 1 MiB", async () => {
    const { post, store, session } = await setup();
    await expect(post({ padding: "a".repeat(1024 * 1024) })).resolves.toMatchObject({
      status: 400,
    });
    await expect(store.read(session.id)).resolves.toBeDefined();
  });
});

describe("BackChannelNeedsAnIndex", () => {
  it("has no back channel with the cookie session", async () => {
    const { issuer } = await setup();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch });
    expect(() => auth.logout.backChannel()).toThrow("config_invalid (sessionSource)");
  });
});

describe("LogoutVectors", () => {
  it.each(file.cases)("$name", async ({ token, accepted }) => {
    const clock = { now: () => new Date(file.now * 1000) };
    const metadata = {
      issuer: file.issuer,
      authorization_endpoint: `${file.issuer}/authorize`,
      token_endpoint: `${file.issuer}/token`,
      jwks_uri: `${file.issuer}/keys`,
    };
    const auth = new ZitadelAuth(
      {
        issuer: file.issuer as never,
        clientId: file.clientId as never,
        redirectUrl: "https://app.example.com/auth/callback",
        secrets: [ZitadelSecret.from("s".repeat(32))],
        lifetime: { idleSeconds: 3600, maxSeconds: 3600 },
      },
      {
        clock,
        fetch: async (input) =>
          Response.json(String(new Request(input).url).endsWith("/keys") ? file.jwks : metadata),
        sessionSource: new ZitadelStoredSession({
          store: new ZitadelMemoryStore(),
          sealer: new ZitadelSealer([ZitadelSecret.from("s".repeat(32))]),
          lifetime: { idleSeconds: 3600, maxSeconds: 3600 },
          clock,
        }),
      },
    );
    const response = await auth.logout.backChannel().receive(
      new Request("https://app.example.com/auth/backchannel-logout", {
        method: "POST",
        body: new URLSearchParams({ logout_token: token }),
      }),
    );
    expect(response.status === 200).toBe(accepted);
  });
});

describe("AHostedLogoutClearsTheCookieWhenTheServerIsDown", () => {
  it("goes to the return page", async () => {
    const auth = new ZitadelAuth(
      {
        issuer: "https://id.example.com" as never,
        projectId: ZitadelProjectId.from("abc"),
        projectSecret: ZitadelSecret.from("x"),
        defaultReturnTo: "/bye",
      },
      { fetch: () => Promise.reject(new Error("down")) },
    );
    const redirect = await auth.logout.start(
      new Request("https://app.example.com/auth/logout", {
        method: "POST",
        headers: { cookie: "__Host-zitadel_session_abc=tok" },
      }),
    );
    expect(redirect.location).toBe("/bye");
    expect(redirect.cookies).toEqual([
      "__Host-zitadel_session_abc=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure",
    ]);
  });
});

describe("LogoutOnlyReturnsToThisSite", () => {
  it.each([
    ["/orders?page=2", "/orders?page=2"],
    ["/", "/"],
    ["//evil.example.com", "/"],
    ["/\\evil.example.com", "/"],
    ["/%2F%2Fevil.example.com", "/"],
    ["/%5Cevil.example.com", "/"],
    ["https://evil.example.com/a", "/"],
    ["javascript:alert(1)", "/"],
    ["orders", "/"],
  ])("returns from %s to %s", async (returnTo, location) => {
    const { auth } = await setup();
    const request = new Request("https://app.example.com/logout");
    await expect(auth.logout.start(request, { returnTo })).resolves.toMatchObject({ location });
  });
});
