import { httpClient } from "@shared/lib/http-client";
import { PlaygroundRepository } from "../domain/playground.repository";
import { PlaygroundRequest, PlaygroundResult } from "../domain/playground.entity";

export class PlaygroundRepositoryImpl implements PlaygroundRepository {
  async executeQuery(request: PlaygroundRequest): Promise<PlaygroundResult> {
    const data = await httpClient.post<{ result: PlaygroundResult }>(
      "/admin/playground/query",
      request
    );
    return data.result;
  }
}
