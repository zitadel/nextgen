export default {
  entry: [
    "custom-elements-manifest.config.mjs",
    "scripts/check-standalone-artifact.d.mts",
    // A tsdown entry with no npm export: the Go login SDK's generator reads
    // the built file from dist/, so nothing imports the source.
    "src/passkey-standalone.ts",
    "src/signup-pow-standalone.ts",
  ],
  ignore: ["knip.config.js"],
};
