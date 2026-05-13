import { User } from "./user.entity";

export interface LoginResult {
  token: string;
  user: User;
}

export interface AuthRepository {
  login(credentials: { username: string; password: string }): Promise<LoginResult>;
  logout(): Promise<void>;
  me(): Promise<User>;
}
