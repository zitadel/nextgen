import { ZitadelClientDocument } from "../src/mcp/client-document.ts";

describe("a client ID metadata document", () => {
  it("is served at its own address", async () => {
    const url = new URL("https://app.example.com/client.json");
    const document = new ZitadelClientDocument({
      url,
      info: { name: "todos", redirectUrls: [new URL("https://app.example.com/cb")] },
    });
    const response = await document.handler()(new Request(url));
    await expect(response.json()).resolves.toMatchObject({ client_id: url.href });
  });
});

describe("a client ID metadata document that is refused", () => {
  const made = (url: string) => () =>
    new ZitadelClientDocument({
      url: new URL(url),
      info: { name: "todos", redirectUrls: [new URL("https://app.example.com/cb")] },
    });

  it.each(["http://app.example.com/client.json", "https://app.example.com"])(
    "cannot use %s as client ID",
    (url) => {
      expect(made(url)).toThrow("config_invalid");
    },
  );

  it("serves the document only for reading", async () => {
    const url = "https://app.example.com/client.json";
    const response = await made(url)().handler()(new Request(url, { method: "POST" }));
    expect(response.status).toBeGreaterThanOrEqual(400);
  });
});
