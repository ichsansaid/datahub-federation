import { ServiceInfo, CompatibilityMode } from "./service.entity";
import { PaginatedResponse } from "@shared/lib/types";

export interface ServiceRepository {
  listServices(params?: { limit?: number; offset?: number }): Promise<PaginatedResponse<ServiceInfo>>;
  setBaseURL(serviceName: string, baseURL: string): Promise<void>;
  setCompatibility(serviceName: string, mode: CompatibilityMode): Promise<void>;
}
