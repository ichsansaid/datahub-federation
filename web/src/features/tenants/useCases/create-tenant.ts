import { TenantRepository } from "../domain/tenant.repository";
import { Tenant } from "../domain/tenant.entity";

export async function createTenant(
  repo: TenantRepository,
  data: { name: string; api_key: string }
): Promise<Tenant> {
  return repo.createTenant(data);
}
