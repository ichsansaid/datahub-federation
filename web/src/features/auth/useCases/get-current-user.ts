import { AuthRepository } from "../domain/auth.repository";
import { User } from "../domain/user.entity";

export async function getCurrentUser(repo: AuthRepository): Promise<User> {
  return repo.me();
}
