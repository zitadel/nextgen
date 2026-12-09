import type {
  CreateProject201,
  CreateProjectBody,
  GetProject200,
  ListMyProjects200ProjectsItem,
  ListMyProjectsParams,
} from "@zitadel/api/generated/model";
import { Paging } from "@zitadel/api/runtime/paging";

import { pagedFunctions } from "@/lib/backend/client";
import { ApiService, type Page, type PageOptions } from "@/lib/backend/api-service";

/** A project, as a read returns it. */
export type Project = GetProject200;

/** What creating a project takes: its name, the origins it admits and whether to seed defaults. */
export type ProjectInput = Readonly<CreateProjectBody>;

/** A project as creation returns it, with the secrets that are never shown again. */
export type CreatedProject = CreateProject201;

/** One of the projects a person can act on, as the list of theirs reports it. */
export type MyProject = Readonly<ListMyProjects200ProjectsItem>;

/**
 * The projects of a server: reading one, listing those a person can act on,
 * and creating one.
 *
 * @remarks
 * A Service Layer (Fowler, PoEAA) over the generated API client, which plays
 * the Gateway: a command says what should happen and never which endpoint
 * serves it. It is the one service bound to a client alone, because it is what
 * brings a project into being.
 */
export class ProjectService extends ApiService {
  /**
   * Read one project.
   *
   * @param projectId - The project to read.
   * @returns The project, with its origins.
   */
  async get(projectId: string): Promise<Project> {
    return this.client.getProject(projectId);
  }

  /**
   * List the projects the person whose credential the client holds can act
   * on, a page at a time. The platform's own project is never one of them: it
   * is the platform, which the platform commands act on.
   *
   * @param query - The page size, the cursor to continue from, a name to look for and the order.
   * @param options - `all` to drain every page instead of reading one.
   * @returns The items read, and the cursor to the next page when one remains.
   */
  async mine(
    query: Omit<ListMyProjectsParams, "exclude_platform"> = {},
    options: PageOptions = {},
  ): Promise<Page<MyProject>> {
    const paging = new Paging(pagedFunctions.listMyProjects);
    return paging.collect(this.client.listMyProjects.pages({ ...query, exclude_platform: true }), {
      all: options.all === true,
    });
  }

  /**
   * Create a project.
   *
   * @param input - The name, the origins it admits and whether to seed defaults.
   * @returns The project with its id and the secrets, which are never shown again.
   */
  async create(input: ProjectInput): Promise<CreatedProject> {
    return this.client.createProject(input);
  }
}
