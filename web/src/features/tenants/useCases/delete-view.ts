import { TenantRepository } from "../domain/tenant.repository";

export async function deleteView(
  repo: TenantRepository,
  viewId: string
): Promise<void> {
  return repo.deleteView(viewId);
}
