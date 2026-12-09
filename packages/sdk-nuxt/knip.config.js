export default {
  entry: [
    "tsdown.config.ts",
    "src/index.ts",
    "src/module.ts",
    "src/server.ts",
    "src/client.ts",
    "src/components.ts",
    "src/runtime/**/*.ts",
  ],
  ignore: ["knip.config.js"],
  ignoreDependencies: ["@babel/core"],
};
