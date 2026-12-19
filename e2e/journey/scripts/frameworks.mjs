export const frameworkIds = [
  "next",
  "nuxt",
  "react",
  "vue",
  "angular",
  "solid",
  "svelte",
  "qwik",
  "sveltekit",
  "tanstack-start",
  "solid-start",
  "qwik-router",
  "astro",
  "remix",
];

/**
 * Frameworks whose journeys can be run by hand (`--framework sveltekit`) but
 * which the CI fresh-app matrix skips, to keep a pull request's run short.
 * Their apps are proven on every change by the conformance lane
 * (conformance/fixtures/<id>), the app a journey copies.
 */
export const ciExcludedFrameworkIds = [
  "sveltekit",
  "tanstack-start",
  "solid-start",
  "qwik-router",
  "astro",
  "remix",
];

/** The frameworks the CI fresh-app matrix runs. */
export const ciFrameworkIds = frameworkIds.filter((id) => !ciExcludedFrameworkIds.includes(id));

/**
 * The runner's `--ci` set (fresh-app matrix, passkey preset, remote https).
 * Each journey of it, `<variant>/<framework>`, is a turbo task of its own
 * (`journey:<id>` in e2e/package.json and e2e/turbo.json);
 * frameworks.test.mjs fails when the two disagree.
 */
export function ciJourneyVariants({ matrix = "full" } = {}) {
  return [
    {
      id: "fresh-app",
      preset: "",
      remote: false,
      frameworkIds: matrix === "single" ? ["next"] : [...ciFrameworkIds],
    },
    {
      id: "passkey",
      preset: "passkey-first",
      remote: false,
      frameworkIds: ["next"],
    },
    // The app's dev proxy against an https server that answers only to its
    // own name, as the hosted cloud does. React stands for the shared Vite
    // proxy; passkey-first because the passkey ceremony depends most on the
    // server seeing the app's origin.
    {
      id: "remote",
      preset: "passkey-first",
      remote: true,
      frameworkIds: ["react"],
    },
  ];
}

/** Every journey of the `--ci` set, as `<variant>/<framework>`. */
export const ciJourneyIds = ciJourneyVariants().flatMap((variant) =>
  variant.frameworkIds.map((id) => `${variant.id}/${id}`),
);

const viteDevArgs = (port) => ["run", "dev", "--", "--host", "localhost", "--port", String(port)];

/**
 * The journey frameworks. `publicPrefix` is the prefix the app's browser code
 * reads the project's id and publishable key under, which `project create
 * --public-prefix` writes into .env.local, as the framework's SDK skill says.
 */
export const frameworks = [
  {
    id: "next",
    displayName: "Next.js",
    sdkPackageDir: "packages/sdk-next",
    publicPrefix: "NEXT_PUBLIC_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: true,
    devServerArgs: (port) => [
      "run",
      "dev",
      "--",
      "--hostname",
      "localhost",
      "--port",
      String(port),
    ],
  },
  {
    id: "nuxt",
    displayName: "Nuxt",
    sdkPackageDir: "packages/sdk-nuxt",
    publicPrefix: "NUXT_PUBLIC_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: true,
    devServerArgs: viteDevArgs,
  },
  {
    id: "react",
    displayName: "React",
    sdkPackageDir: "packages/sdk-react",
    publicPrefix: "VITE_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: false,
    devServerArgs: viteDevArgs,
  },
  {
    id: "vue",
    displayName: "Vue",
    sdkPackageDir: "packages/sdk-vue",
    publicPrefix: "VITE_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: false,
    devServerArgs: viteDevArgs,
  },
  {
    id: "angular",
    displayName: "Angular",
    sdkPackageDir: "packages/sdk-angular",
    // zitadel-ng.cjs hands the id and publishable key to the app itself.
    publicPrefix: undefined,
    readyPath: "/login",
    expectsProtectedRouteRedirect: false,
    devServerArgs: viteDevArgs,
  },
  {
    id: "solid",
    displayName: "Solid",
    sdkPackageDir: "packages/sdk-solid",
    publicPrefix: "VITE_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: false,
    devServerArgs: viteDevArgs,
  },
  {
    id: "svelte",
    displayName: "Svelte",
    sdkPackageDir: "packages/sdk-svelte",
    publicPrefix: "VITE_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: false,
    devServerArgs: viteDevArgs,
  },
  {
    id: "qwik",
    displayName: "Qwik",
    sdkPackageDir: "packages/sdk-qwik",
    publicPrefix: "VITE_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: false,
    devServerArgs: viteDevArgs,
  },
  {
    id: "sveltekit",
    displayName: "SvelteKit",
    sdkPackageDir: "packages/sdk-sveltekit",
    publicPrefix: "VITE_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: true,
    devServerArgs: viteDevArgs,
  },
  {
    id: "tanstack-start",
    displayName: "TanStack Start",
    sdkPackageDir: "packages/sdk-tanstack-start",
    publicPrefix: "VITE_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: true,
    devServerArgs: viteDevArgs,
  },
  {
    id: "solid-start",
    displayName: "SolidStart",
    sdkPackageDir: "packages/sdk-solid-start",
    publicPrefix: "VITE_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: true,
    devServerArgs: viteDevArgs,
  },
  {
    id: "qwik-router",
    displayName: "Qwik Router",
    sdkPackageDir: "packages/sdk-qwik-router",
    publicPrefix: "PUBLIC_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: true,
    devServerArgs: viteDevArgs,
  },
  {
    id: "astro",
    displayName: "Astro",
    sdkPackageDir: "packages/sdk-astro",
    publicPrefix: "PUBLIC_",
    readyPath: "/login",
    expectsProtectedRouteRedirect: true,
    devServerArgs: viteDevArgs,
  },
  {
    id: "remix",
    displayName: "Remix",
    sdkPackageDir: "packages/sdk-remix",
    // The app reads the project id on the server, so its browser code needs no public name.
    publicPrefix: undefined,
    readyPath: "/login",
    expectsProtectedRouteRedirect: true,
    devServerArgs: viteDevArgs,
  },
];

export function frameworkForId(id) {
  const framework = frameworks.find((candidate) => candidate.id === id);
  if (!framework) {
    throw new Error(
      `unsupported journey framework "${id}". Expected one of: ${frameworkIds.join(", ")}`,
    );
  }
  return framework;
}

export function appPortFromUrl(appUrl) {
  const url = new URL(appUrl);
  if (url.port) {
    return Number(url.port);
  }
  return url.protocol === "https:" ? 443 : 80;
}
