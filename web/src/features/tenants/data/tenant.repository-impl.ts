import { httpClient } from "@shared/lib/http-client";
import { TenantRepository } from "../domain/tenant.repository";
import { Tenant, TenantView } from "../domain/tenant.entity";
import { CreateViewRequest, UpdateViewRequest } from "../domain/view.entity";
import { PaginatedResponse, PaginationMeta } from "@shared/lib/types";

export class TenantRepositoryImpl implements TenantRepository {
  async listTenants(params?: { limit?: number; offset?: number }): Promise<PaginatedResponse<Tenant>> {
    const queryParams = new URLSearchParams();
    if (params?.limit !== undefined) queryParams.set("limit", String(params.limit));
    if (params?.offset !== undefined) queryParams.set("offset", String(params.offset));
    const query = queryParams.toString();
    const path = `/admin/tenants${query ? `?${query}` : ""}`;

    const data = await httpClient.get<{ tenants: Tenant[]; pagination: PaginationMeta }>(path);
    return { items: data.tenants, pagination: data.pagination };
  }

  async createTenant(data: { name: string; api_key: string }): Promise<Tenant> {
    const result = await httpClient.post<{ tenant: Tenant }>("/admin/tenants", data);
    return result.tenant;
  }

  async deleteTenant(id: string): Promise<void> {
    await httpClient.del<null>(`/admin/tenants/${id}`);
  }

  async listViews(tenantId: string, params?: { limit?: number; offset?: number }): Promise<PaginatedResponse<TenantView>> {
    const queryParams = new URLSearchParams();
    if (params?.limit !== undefined) queryParams.set("limit", String(params.limit));
    if (params?.offset !== undefined) queryParams.set("offset", String(params.offset));
    const query = queryParams.toString();
    const path = `/admin/tenants/${tenantId}/views${query ? `?${query}` : ""}`;

    const data = await httpClient.get<{ views: TenantView[]; pagination: PaginationMeta }>(path);
    return { items: data.views, pagination: data.pagination };
  }

  async createView(data: CreateViewRequest): Promise<TenantView> {
    const { tenantId, ...body } = data;
    const result = await httpClient.post<{ view: TenantView }>(`/admin/tenants/${tenantId}/views`, body);
    return result.view;
  }

  async updateView(viewId: string, data: UpdateViewRequest): Promise<TenantView> {
    const result = await httpClient.put<{ view: TenantView }>(`/admin/views/${viewId}`, data);
    return result.view;
  }

  async deleteView(viewId: string): Promise<void> {
    await httpClient.del<null>(`/admin/views/${viewId}`);
  }
}
