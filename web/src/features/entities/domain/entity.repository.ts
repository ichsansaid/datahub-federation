import { ServiceEntity } from "./entity.entity";

export interface EntityRepository {
  getEntitiesByService(serviceName: string): Promise<ServiceEntity[]>;
}
