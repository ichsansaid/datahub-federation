import { ServiceRepository } from "../domain/service.repository";
import { CompatibilityMode } from "../domain/service.entity";

export async function setCompatibility(
  repo: ServiceRepository,
  serviceName: string,
  mode: CompatibilityMode
): Promise<void> {
  return repo.setCompatibility(serviceName, mode);
}
