// Embedded login's recorded run (showcase/runs.ts says how it was
// recorded): the flow file's diff against setup's for each flow it
// deployed, as `git diff --no-color` printed it, and each deploy's last
// line. The picture (login-ownership-frame.tsx) draws them line by line.

import type { FlowChoice } from "./login-ownership";

// Setup's flow to the passkey-first preset's (the preset's own flow file,
// from Sign-in methods' recorded setup).
const PASSKEY_FIRST = `diff --git a/.zitadel/flows/default-login.json b/.zitadel/flows/default-login.json
index 10a71a4..2e8f9c9 100644
--- a/.zitadel/flows/default-login.json
+++ b/.zitadel/flows/default-login.json
@@ -2,10 +2,45 @@
   "$schema": "../meta/flow-definition.json",
   "name": "default-login",
   "purposes": {
-    "login": "identifier",
+    "login": "passkey-first",
     "register": "register"
   },
   "steps": [
+    {
+      "actions": [
+        {
+          "kind": "passkey",
+          "name": "passkey",
+          "primary": true,
+          "text_key": "passkey-first.action.passkey"
+        },
+        {
+          "kind": "navigate",
+          "name": "email_fallback",
+          "primary": false,
+          "text_key": "passkey-first.action.email_fallback"
+        },
+        {
+          "kind": "navigate",
+          "name": "register",
+          "primary": false,
+          "text_key": "identifier.action.register.link"
+        }
+      ],
+      "fields": [],
+      "name": "passkey-first",
+      "transitions": {
+        "email_fallback": {
+          "target": "identifier"
+        },
+        "passkey": {
+          "target": "done"
+        },
+        "register": {
+          "purpose": "register"
+        }
+      }
+    },
     {
       "actions": [
         {
@@ -14,6 +49,12 @@
           "primary": true,
           "text_key": "identifier.action.continue"
         },
+        {
+          "kind": "passkey",
+          "name": "passkey",
+          "primary": false,
+          "text_key": "identifier.action.passkey"
+        },
         {
           "kind": "navigate",
           "name": "register",
@@ -26,6 +67,9 @@
       ],
       "name": "identifier",
       "transitions": {
+        "passkey": {
+          "target": "done"
+        },
         "register": {
           "purpose": "register"
         },
@@ -44,6 +88,12 @@
           "name": "submit",
           "primary": true,
           "text_key": "password.action.signin"
+        },
+        {
+          "kind": "passkey",
+          "name": "passkey",
+          "primary": false,
+          "text_key": "password.action.passkey"
         }
       ],
       "fields": [
@@ -51,6 +101,9 @@
       ],
       "name": "password",
       "transitions": {
+        "passkey": {
+          "target": "done"
+        },
         "submit": {
           "target": "done"
         }
@@ -58,10 +111,16 @@
     },
     {
       "actions": [
+        {
+          "kind": "passkey_register",
+          "name": "passkey_register",
+          "primary": true,
+          "text_key": "register.action.passkey"
+        },
         {
           "kind": "submit",
           "name": "submit",
-          "primary": true,
+          "primary": false,
           "text_key": "register.action.password"
         },
         {
@@ -76,6 +135,9 @@
       ],
       "name": "register",
       "transitions": {
+        "passkey_register": {
+          "target": "done"
+        },
         "sign_in": {
           "purpose": "login"
         },`;

// Setup's flow to the email and the password on one screen
// (apps/docs/content/docs/guides/edit-login-flow.mdx).
const ONE_SCREEN = `diff --git a/.zitadel/flows/default-login.json b/.zitadel/flows/default-login.json
index 10a71a4..a891458 100644
--- a/.zitadel/flows/default-login.json
+++ b/.zitadel/flows/default-login.json
@@ -22,7 +22,8 @@
         }
       ],
       "fields": [
-        "email"
+        "email",
+        "x-auth-methods#password"
       ],
       "name": "identifier",
       "transitions": {
@@ -30,7 +31,7 @@
           "purpose": "register"
         },
         "submit": {
-          "target": "password"
+          "target": "done"
         },
         "user_not_found": {
           "target": "register"`;

/** Each flow's diff against setup's, and the release its deploy made live. */
export const FLOW_RUNS: Record<FlowChoice, { diff: string; release: string }> = {
  "password-first": {
    diff: "",
    release: "Release sha256:ad7a8162b8f6 is now live on http://localhost:3000.",
  },
  "passkey-first": {
    diff: PASSKEY_FIRST,
    release: "Release sha256:b4586475e4c2 is now live on http://localhost:3000.",
  },
  "one-screen": {
    diff: ONE_SCREEN,
    release: "Release sha256:43661ef64e02 is now live on http://localhost:3000.",
  },
};
