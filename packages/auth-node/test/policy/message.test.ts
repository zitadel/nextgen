import { parseStrict } from "../../src/policy/message.ts";

describe("ParseAgreesWithTheServer", () => {
  it.each([
    '{"a":1,"a":2}',
    '{"method":"x","Method":"y"}',
    '{"params":{"NAME":"x"}}',
    '{"params":{"arguments":{"Name":"a","name":"b"}}}',
    '{"params":{"arguments":{"\\u017fize":1}}}',
    '{"params":{"Arguments":{}}}',
    `${"[".repeat(65)}${"]".repeat(65)}`,
    "{",
  ])("refuses %s", async (text) => {
    expect(() => parseStrict(text)).toThrow();
  });
});

describe("Parse", () => {
  it("keeps the case of tool arguments", async () => {
    const body =
      '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"team_id":"a","Name":"data"}}}';
    expect(parseStrict(body)).toEqual(JSON.parse(body));
  });

  it.each([
    '[{"method":"ping"}]',
    '{"method":"ping","method":"tools/call"}',
    '{"method":"ping","Method":"tools/call"}',
    '{"Method":"tools/call"}',
    '{"method":"tools/call","params":{"Name":"x"}}',
    '{"method":"tools/call","params":{"name":"a","arguments":{"t":1,"t":2}}}',
    '{"method":1}',
    '{"method":"ping"} {}',
    "",
  ])("refuses %j", async (bad) => {
    expect(() => parseStrict(bad), bad).toThrow();
  });

  it("refuses a string that never ends", () => {
    const start = performance.now();
    expect(() => parseStrict(`"${'\\"'.repeat(100_000)}`)).toThrow(SyntaxError);
    expect(performance.now() - start).toBeLessThan(1000);
  });
});
