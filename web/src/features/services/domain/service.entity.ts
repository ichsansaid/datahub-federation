export interface ServiceInfo {
  ID: string;
  Name: string;
  BaseURL: string;
  RootPath: string;
  Path: string;
  Entities: string[];
  CompatMode: CompatibilityMode;
  CreatedAt: string;
  UpdatedAt: string;
}

export type CompatibilityMode = "BACKWARD" | "FORWARD" | "FULL" | "NONE";
