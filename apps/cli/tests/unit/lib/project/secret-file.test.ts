import { chmod, mkdir, readdir, readFile, stat, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { warnings } from "@/lib/ui";
import { Project } from "@/lib/project";
import { SecretFile } from "@/lib/project/secret-file";
import { scratchDir } from "@tests/fixtures/scratch";
import { rejectionOf } from "@tests/helpers/thrown-value";

describe("Project.lockDown", () => {
  it("warns instead of throwing when the mode cannot be applied", async () => {
    warnings.take();
    const missing = join(await scratchDir("zitadel-secret-file-"), "gone");

    await expect(Project.lockDown(missing, 0o600)).resolves.toBeUndefined();

    expect(warnings.take()).toEqual([expect.stringContaining("could not set it to 0600 (ENOENT)")]);
  });
});

describe("SecretFile.isSecure", () => {
  it("is true for an owner-only file", async () => {
    const file = join(await scratchDir("zitadel-secret-file-"), "secret");
    await writeFile(file, "x");
    await chmod(file, 0o600);

    expect(await SecretFile.isSecure(file)).toBe(true);
  });

  it("leaves nothing behind beside the file", async () => {
    const dir = await scratchDir("zitadel-secret-file-");
    const file = join(dir, "secret");
    await writeFile(file, "x");
    await chmod(file, 0o644);

    await SecretFile.isSecure(file);

    expect(await readdir(dir)).toEqual(["secret"]);
  });

  it.skipIf(process.platform === "win32")(
    "leaves the secret alone when a link is planted under the probe's old name",
    async () => {
      const dir = await scratchDir("zitadel-secret-file-");
      const file = join(dir, "secret");
      await writeFile(file, "x");
      await chmod(file, 0o644);
      await symlink("secret", join(dir, `.modes-probe-${process.pid}`));

      await SecretFile.isSecure(file);

      expect(await readFile(file, "utf8")).toBe("x");
    },
  );

  it("is true again once the file is secured", async () => {
    const file = join(await scratchDir("zitadel-secret-file-"), "secret");
    await writeFile(file, "x");
    await chmod(file, 0o644);

    await SecretFile.secure(file);

    expect(await SecretFile.isSecure(file)).toBe(true);
  });
});

describe("SecretFile.secure", () => {
  it.skipIf(process.platform === "win32")(
    "leaves the mode of the file a linked secret points at alone",
    async () => {
      const dir = await scratchDir("zitadel-secret-file-");
      const away = join(dir, "elsewhere");
      await writeFile(away, "x");
      await chmod(away, 0o644);
      await symlink(away, join(dir, "secret"));
      warnings.take();

      await SecretFile.secure(join(dir, "secret"));

      expect((await stat(away)).mode & 0o777).toBe(0o644);
    },
  );
});

describe("SecretFile.write", () => {
  it.skipIf(process.platform === "win32")(
    "refuses to write through a linked folder, and writes nothing outside the project",
    async () => {
      const base = await scratchDir("zitadel-secret-file-");
      const project = join(base, "project");
      const outside = join(base, "outside");
      await mkdir(project);
      await mkdir(outside);
      await symlink(outside, join(project, ".zitadel"));

      const error = await rejectionOf(() => {
        return new SecretFile(join(project, ".zitadel", "secret"), project).write("s3cret");
      });

      expect(error).toMatchObject({ code: "ELINK" });

      expect(await readdir(outside)).toEqual([]);
    },
  );

  it.skipIf(process.platform === "win32")(
    "refuses to write through a link to another file in the project, and leaves that file alone",
    async () => {
      const project = await scratchDir("zitadel-secret-file-");
      await writeFile(join(project, "README.md"), "readme\n");
      await symlink("README.md", join(project, ".env.local"));

      const error = await rejectionOf(() => {
        return new SecretFile(join(project, ".env.local"), project).write("CLIENT_SECRET=s3cret\n");
      });

      expect(error).toMatchObject({ code: "ELINK" });
      expect(await readFile(join(project, "README.md"), "utf8")).toBe("readme\n");
    },
  );
});
