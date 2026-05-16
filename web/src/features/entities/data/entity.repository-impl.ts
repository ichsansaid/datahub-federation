import { httpClient } from "@shared/lib/http-client";
import { EntityRepository } from "../domain/entity.repository";
import { ServiceEntity } from "../domain/entity.entity";

export class EntityRepositoryImpl implements EntityRepository {
  async getEntitiesByService(serviceName: string): Promise<ServiceEntity[]> {
    const data = await httpClient.get<{ entities: ServiceEntity[] }>(
      `/admin/services/${encodeURIComponent(serviceName)}/entities`
    );
    return data.entities;
  }
}
