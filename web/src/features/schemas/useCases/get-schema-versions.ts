import { SchemaRepository } from "../domain/schema.repository";
import { PaginatedResponse } from "@shared/lib/types";
import { SchemaVersion } from "../domain/schema.entity";

export async function getSchemaVersions(
  repo: SchemaRepository,
  serviceName: string,
  params?: { limit?: number; offset?: number }
): Promise<PaginatedResponse<SchemaVersion>> {
  return repo.getVersions(serviceName, params);
}
