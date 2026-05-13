import { Tenant, TenantView } from "./tenant.entity";
import { CreateViewRequest, UpdateViewRequest } from "./view.entity";
import { PaginatedResponse } from "@shared/lib/types";

export interface TenantRepository {
  listTenants(params?: { limit?: number; offset?: number }): Promise<PaginatedResponse<Tenant>>;
  createTenant(data: { name: string; api_key: string }): Promise<Tenant>;
  deleteTenant(id: string): Promise<void>;

  listViews(tenantId: string, params?: { limit?: number; offset?: number }): Promise<PaginatedResponse<TenantView>>;
  createView(data: CreateViewRequest): Promise<TenantView>;
  updateView(viewId: string, data: UpdateViewRequest): Promise<TenantView>;
  deleteView(viewId: string): Promise<void>;
}
