import { TenantRepository } from "../domain/tenant.repository";

export async function deleteTenant(
  repo: TenantRepository,
  id: string
): Promise<void> {
  return repo.deleteTenant(id);
}
