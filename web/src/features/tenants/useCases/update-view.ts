import { TenantRepository } from "../domain/tenant.repository";
import { TenantView } from "../domain/tenant.entity";
import { UpdateViewRequest } from "../domain/view.entity";

export async function updateView(
  repo: TenantRepository,
  viewId: string,
  data: UpdateViewRequest
): Promise<TenantView> {
  return repo.updateView(viewId, data);
}
