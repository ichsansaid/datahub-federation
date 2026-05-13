import { httpClient } from "@shared/lib/http-client";
import { AuthRepository, LoginResult } from "../domain/auth.repository";
import { User } from "../domain/user.entity";

export class AuthRepositoryImpl implements AuthRepository {
  async login(credentials: { username: string; password: string }): Promise<LoginResult> {
    return httpClient.post<LoginResult>("/admin/auth/login", credentials);
  }

  async logout(): Promise<void> {
    await httpClient.post<null>("/admin/auth/logout");
  }

  async me(): Promise<User> {
    return httpClient.get<User>("/admin/auth/me");
  }
}
