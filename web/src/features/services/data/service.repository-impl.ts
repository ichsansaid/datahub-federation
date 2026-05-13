import { httpClient } from "@shared/lib/http-client";
import { ServiceRepository } from "../domain/service.repository";
import { ServiceInfo, CompatibilityMode } from "../domain/service.entity";
import { PaginatedResponse, PaginationMeta } from "@shared/lib/types";

export class ServiceRepositoryImpl implements ServiceRepository {
  async listServices(params?: { limit?: number; offset?: number }): Promise<PaginatedResponse<ServiceInfo>> {
    const queryParams = new URLSearchParams();
    if (params?.limit !== undefined) queryParams.set("limit", String(params.limit));
    if (params?.offset !== undefined) queryParams.set("offset", String(params.offset));
    const query = queryParams.toString();
    const path = `/admin/services${query ? `?${query}` : ""}`;

    const data = await httpClient.get<{ services: ServiceInfo[]; pagination: PaginationMeta }>(path);
    return { items: data.services, pagination: data.pagination };
  }

  async setBaseURL(serviceName: string, baseURL: string): Promise<void> {
    await httpClient.put<{ message: string }>(
      `/admin/services/${encodeURIComponent(serviceName)}/base-url`,
      { base_url: baseURL }
    );
  }

  async setCompatibility(serviceName: string, mode: CompatibilityMode): Promise<void> {
    await httpClient.put<{ message: string }>(
      `/admin/services/${encodeURIComponent(serviceName)}/compatibility`,
      { mode }
    );
  }
}
