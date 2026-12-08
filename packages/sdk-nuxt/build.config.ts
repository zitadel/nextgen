// `nuxt-module-build` bundles src/module.ts and ships src/runtime file by file; these are the
// package's other entries.
export default {
  entries: ["src/index", "src/server", "src/client", "src/components"],
};
