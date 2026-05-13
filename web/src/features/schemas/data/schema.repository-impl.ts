import { httpClient } from "@shared/lib/http-client";
import { SchemaRepository } from "../domain/schema.repository";
import { SchemaVersion } from "../domain/schema.entity";
import { PaginatedResponse, PaginationMeta } from "@shared/lib/types";

export class SchemaRepositoryImpl implements SchemaRepository {
  async getVersions(
    serviceName: string,
    params?: { limit?: number; offset?: number }
  ): Promise<PaginatedResponse<SchemaVersion>> {
    const queryParams = new URLSearchParams();
    if (params?.limit !== undefined) queryParams.set("limit", String(params.limit));
    if (params?.offset !== undefined) queryParams.set("offset", String(params.offset));
    const query = queryParams.toString();
    const path = `/admin/schemas/${encodeURIComponent(serviceName)}/versions${query ? `?${query}` : ""}`;

    const data = await httpClient.get<{ versions: SchemaVersion[]; pagination: PaginationMeta }>(path);
    return { items: data.versions, pagination: data.pagination };
  }
}
