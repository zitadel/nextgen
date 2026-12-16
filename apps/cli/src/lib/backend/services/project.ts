import type {
  CreateProject201,
  CreateProjectBody,
  GetProject200,
  ListResidencies200ResidenciesItem,
} from "@zitadel/api/generated/model";

import { ApiService } from "@/lib/backend/api-service";

/** A project, as a read returns it. */
export type Project = GetProject200;

/** What creating a project takes: its name, the origins it admits and whether to seed defaults. */
export type ProjectInput = Readonly<CreateProjectBody>;

/** A project as creation returns it, with the secrets that are never shown again. */
export type CreatedProject = CreateProject201;

/**
 * A cell a project can be created in (ADR 102 §11): its id, the residency a
 * create names, and where it keeps its projects' data.
 */
export type Residency = Readonly<ListResidencies200ResidenciesItem>;

/**
 * The projects of a server: reading one, creating one, and the cells one can
 * be created in.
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
   * Create a project.
   *
   * @param input - The name, the origins it admits and whether to seed defaults.
   * @param residency - The cell to create it in, which only a person who is
   *   signed in names; left out, the server decides.
   * @returns The project with its id and the secrets, which are never shown again.
   */
  async create(input: ProjectInput, residency?: string): Promise<CreatedProject> {
    return residency === undefined
      ? this.client.createProject(input)
      : this.client.createProject(input, { residency });
  }

  /**
   * The cells a project can be created in, which anyone may read. A server
   * without cells (`all`) lists none.
   *
   * @returns The cells, by id.
   */
  async residencies(): Promise<readonly Residency[]> {
    return (await this.client.listResidencies()).residencies;
  }
}
