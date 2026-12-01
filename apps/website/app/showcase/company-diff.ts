// The commit User management's recorded run made (showcase/runs.ts): the
// company added to the user schema and required, and the sign-up step asking
// for it, as `git diff --no-color HEAD~1 HEAD` printed it, cut to each
// file's path and hunks, never reworded. The picture (schema-diff-frame.tsx)
// draws it line by line.
const GIT_DIFF = `diff --git a/.zitadel/flows/default-login.json b/.zitadel/flows/default-login.json
index 10a71a4..73aed36 100644
--- a/.zitadel/flows/default-login.json
+++ b/.zitadel/flows/default-login.json
@@ -72,7 +72,8 @@
         }
       ],
       "fields": [
-        "email"
+        "email",
+        "company"
       ],
       "name": "register",
       "transitions": {
diff --git a/.zitadel/schemas/default-human-user.json b/.zitadel/schemas/default-human-user.json
index 83224ad..bc34464 100644
--- a/.zitadel/schemas/default-human-user.json
+++ b/.zitadel/schemas/default-human-user.json
@@ -10,10 +10,15 @@
       "format": "email",
       "type": "string",
       "x-unique": "project"
+    },
+    "company": {
+      "description": "The company the user works for.",
+      "type": "string"
     }
   },
   "required": [
-    "email"
+    "email",
+    "company"
   ],
   "title": "DefaultHumanUserSchema",
   "type": "object",`;

/** A line of a diff: kept as it was, added, or removed, without its marker. */
export type DiffLine = { kind: "context" | "added" | "removed"; text: string };

/** One file's part of the diff: its path and its lines, hunk by hunk. */
export type FileDiff = { path: string; lines: DiffLine[] };

/** A `git diff`'s files, each its path and its lines, hunk by hunk, without the headers. */
export function parseGitDiff(diff: string): FileDiff[] {
  const files: FileDiff[] = [];
  for (const line of diff.split("\n")) {
    const header = /^diff --git a\/(\S+) b\//.exec(line);
    if (header?.[1]) {
      files.push({ path: header[1], lines: [] });
      continue;
    }
    const file = files.at(-1);
    if (!file || /^(index |--- |\+\+\+ |@@ )/.test(line)) {
      continue;
    }
    const kind = line.startsWith("+") ? "added" : line.startsWith("-") ? "removed" : "context";
    file.lines.push({ kind, text: line.slice(1) });
  }
  return files;
}

const FILES = parseGitDiff(GIT_DIFF);

/** The schema file's part: the new field and its place in `required`. */
export const SCHEMA_DIFF = FILES.find(({ path }) => path.includes("/schemas/")) as FileDiff;

/** The flow file's part: the sign-up step asking for the field. */
export const FLOW_DIFF = FILES.find(({ path }) => path.includes("/flows/")) as FileDiff;
