import { basename, dirname, join } from "node:path";
import { parse } from "yaml";

import { Folder } from "@/lib/folder";

/**
 * Where the repository keeps its agent skills, one `<name>/SKILL.md` per
 * skill: the root router and components skills, and each app's and package's
 * own. The same set `npx skills add zitadel/nextgen --full-depth` finds.
 */
const SKILL_GROUPS = ["apps", "packages"] as const;

/**
 * The names of the folders in a folder, or none when it is missing.
 *
 * @param root - The repository's root.
 * @param path - The folder to list, relative to the root.
 * @returns The names of the entries that are folders.
 */
async function folders(root: Folder, path: string): Promise<string[]> {
  const names = (await root.list(path)) ?? [];
  const entries = await Promise.all(
    names.map(async (name) => {
      return { name, entry: await root.stat(`${path}/${name}`) };
    }),
  );
  return entries
    .filter(({ entry }) => {
      return entry?.isDirectory === true;
    })
    .map(({ name }) => {
      return name;
    });
}

/**
 * The `SKILL.md` of every skill in the repository, relative to its root and sorted: those in the
 * root `skills` folder, and in the `skills` folder of each app and package.
 *
 * @param root - The repository's root.
 * @returns The files' paths, relative to the root.
 */
async function skillFiles(root: Folder): Promise<string[]> {
  const members = await Promise.all(
    SKILL_GROUPS.map(async (group) => {
      return (await folders(root, group)).map((member) => {
        return `${group}/${member}/skills`;
      });
    }),
  );
  const found = await Promise.all(
    ["skills", ...members.flat()].map(async (folder) => {
      const names = await folders(root, folder);
      const files = await Promise.all(
        names.map(async (name) => {
          const file = `${folder}/${name}/SKILL.md`;
          return (await root.stat(file))?.isFile === true ? file : undefined;
        }),
      );
      return files.filter((file) => {
        return file !== undefined;
      });
    }),
  );
  return found.flat().sort();
}

export type SkillSource = {
  /** The skill's `name`, which is also its folder's name. */
  name: string;
  /** The folder holding its `SKILL.md` and the files it references. */
  dir: string;
};

/**
 * Every skill in the repository a user installs: all but those whose
 * frontmatter sets `metadata.internal`, which are for working on this
 * repository. Fails on a skill whose `name` is not its folder's, or on two
 * skills of one name, since an agent tells skills apart by name alone.
 *
 * Build-time only: `yaml` is a devDependency, so nothing the CLI runs may
 * import this module.
 */
export async function publicSkills(repoRoot: string): Promise<SkillSource[]> {
  const skills = new Map<string, SkillSource>();
  const root = new Folder(repoRoot);
  for (const file of await skillFiles(root)) {
    const dir = join(repoRoot, dirname(file));
    const frontmatter = await readFrontmatter(root, file);
    if (frontmatter.metadata?.internal === true) {
      continue;
    }
    const name = frontmatter.name;
    if (name !== basename(dir)) {
      throw new Error(`${file} is named ${String(name)}, not after its folder`);
    }
    const other = skills.get(name);
    if (other) {
      throw new Error(`${file} and ${other.dir} are both named ${name}`);
    }
    skills.set(name, { name, dir });
  }
  return [...skills.values()].sort((a, b) => {
    return a.name.localeCompare(b.name);
  });
}

/**
 * Copies {@link publicSkills} into `outDir`, one folder per skill, for
 * `zitadel skills add` to install. Returns the names it copied.
 */
export async function bundleSkills(repoRoot: string, outDir: string): Promise<string[]> {
  const skills = await publicSkills(repoRoot);
  const parent = await Folder.create(dirname(outDir));
  await parent.remove(basename(outDir), { recursive: true, force: true });
  await parent.mkdir(basename(outDir));
  const out = new Folder(outDir);
  for (const skill of skills) {
    await out.copyTreeFrom(new Folder(dirname(skill.dir)), basename(skill.dir), skill.name);
  }
  return skills.map((skill) => {
    return skill.name;
  });
}

type Frontmatter = { name?: unknown; metadata?: { internal?: unknown } };

/**
 * Reads the frontmatter at the top of a skill's `SKILL.md`.
 *
 * @param root - The repository's root.
 * @param file - The file's path, relative to the root.
 * @returns The frontmatter, parsed.
 * @throws When the file is missing, has no frontmatter, or the frontmatter is not valid YAML.
 */
async function readFrontmatter(root: Folder, file: string): Promise<Frontmatter> {
  const text = await root.readIfExists(file);
  if (text === undefined) {
    throw new Error(`${file} does not exist`);
  }
  const match = /^---\r?\n([\s\S]*?)\r?\n---/.exec(text);
  if (!match) {
    throw new Error(`${file} has no frontmatter`);
  }
  return (parse(match[1] ?? "") ?? {}) as Frontmatter;
}
