import { ServiceRepository } from "../domain/service.repository";
import { ServiceInfo } from "../domain/service.entity";
import { PaginatedResponse } from "@shared/lib/types";

export async function listServices(
  repo: ServiceRepository,
  params?: { limit?: number; offset?: number }
): Promise<PaginatedResponse<ServiceInfo>> {
  return repo.listServices(params);
}
