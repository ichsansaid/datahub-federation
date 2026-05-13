import { ServiceRepository } from "../domain/service.repository";

export async function setBaseURL(
  repo: ServiceRepository,
  serviceName: string,
  baseURL: string
): Promise<void> {
  return repo.setBaseURL(serviceName, baseURL);
}
