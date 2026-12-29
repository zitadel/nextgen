export default {
  // The last one is a program the checks start by a command of its own.
  entry: ["src/app-runner.ts", "src/supervisor.ts", "examples/checks/app.mjs"],
  ignore: ["knip.config.js"],
};
