import { TenantRepository } from "../domain/tenant.repository";
import { Tenant } from "../domain/tenant.entity";
import { PaginatedResponse } from "@shared/lib/types";

export async function listTenants(
  repo: TenantRepository,
  params?: { limit?: number; offset?: number }
): Promise<PaginatedResponse<Tenant>> {
  return repo.listTenants(params);
}
