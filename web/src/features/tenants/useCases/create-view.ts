import { TenantRepository } from "../domain/tenant.repository";
import { TenantView } from "../domain/tenant.entity";
import { CreateViewRequest } from "../domain/view.entity";

export async function createView(
  repo: TenantRepository,
  data: CreateViewRequest
): Promise<TenantView> {
  return repo.createView(data);
}
