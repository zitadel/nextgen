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

  it.each(["9007199254740993.0", "1.00000000000000001", "1e-400", "1.5e-9223372036854775808"])(
    "refuses the argument number %s",
    async (number) => {
      expect(() => parseStrict(`{"params":{"arguments":{"n":${number}}}}`)).toThrow(SyntaxError);
    },
  );

  it.each(["1.0000000000000001", "0.1000000000000000000001", "1.5000000000000001e0"])(
    "refuses the fraction that loses digits %s",
    async (number) => {
      expect(() => parseStrict(`{"params":{"arguments":{"n":${number}}}}`)).toThrow(SyntaxError);
    },
  );

  it("refuses a number that loses digits outside the arguments", async () => {
    expect(() => parseStrict('{"params":{"_meta":{"id":9007199254740993}}}')).toThrow(SyntaxError);
  });

  it("refuses a task ID that is a number", async () => {
    expect(() => parseStrict('{"method":"tasks/get","params":{"taskId":1}}')).toThrow(SyntaxError);
  });

  it("keeps exact argument numbers", async () => {
    const body = '{"params":{"arguments":{"n":[1.0,1e30,-1.5e30,0.0,0.30000000000000004]}}}';
    expect(parseStrict(body)).toEqual(JSON.parse(body));
  });

  it("refuses a string that never ends", () => {
    const start = performance.now();
    expect(() => parseStrict(`"${'\\"'.repeat(100_000)}`)).toThrow(SyntaxError);
    expect(performance.now() - start).toBeLessThan(1000);
  });
});
