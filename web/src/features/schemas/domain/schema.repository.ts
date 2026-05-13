import { PaginatedResponse } from "@shared/lib/types";
import { SchemaVersion } from "./schema.entity";

export interface SchemaRepository {
  getVersions(
    serviceName: string,
    params?: { limit?: number; offset?: number }
  ): Promise<PaginatedResponse<SchemaVersion>>;
}
