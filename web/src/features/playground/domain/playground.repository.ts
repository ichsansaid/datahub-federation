import { PlaygroundRequest, PlaygroundResult } from "./playground.entity";

export interface PlaygroundRepository {
  executeQuery(request: PlaygroundRequest): Promise<PlaygroundResult>;
}
