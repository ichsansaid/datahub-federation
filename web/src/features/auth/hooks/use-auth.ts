"use client";

import { useState, useEffect } from "react";
import { User } from "../domain/user.entity";
import { AuthRepositoryImpl } from "../data/auth.repository-impl";

const authRepo = new AuthRepositoryImpl();

export function useAuth() {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    authRepo
      .me()
      .then(setUser)
      .catch((err) => setError(err.message))
      .finally(() => setLoading(false));
  }, []);

  const login = async (username: string, password: string) => {
    setLoading(true);
    try {
      const result = await authRepo.login({ username, password });
      setUser(result.user);
      setError(null);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Login failed");
    } finally {
      setLoading(false);
    }
  };

  const logout = async () => {
    await authRepo.logout();
    setUser(null);
  };

  return { user, loading, error, login, logout };
}
