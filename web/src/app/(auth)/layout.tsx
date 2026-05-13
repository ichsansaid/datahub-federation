"use client";

import { ReactNode } from "react";
import { AuthProvider } from "@/features/auth/context/auth-context";
import { AuthGuard } from "@/features/auth/components/auth-guard";

/**
 * Protected layout for authenticated routes.
 * Wraps all child pages with AuthProvider and AuthGuard.
 */
export default function AuthLayout({ children }: { children: ReactNode }) {
  return (
    <AuthProvider>
      <AuthGuard>{children}</AuthGuard>
    </AuthProvider>
  );
}
