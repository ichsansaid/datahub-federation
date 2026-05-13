"use client";

import { ReactNode } from "react";
import { Permission } from "@features/auth/domain/user.entity";
import { useAuth } from "@features/auth/hooks/use-auth";

interface PermissionGateProps {
  requiredPermission: Permission;
  children: ReactNode;
  fallback?: ReactNode;
}

export function PermissionGate({
  requiredPermission,
  children,
  fallback = null,
}: PermissionGateProps) {
  const { user, loading } = useAuth();

  if (loading) return null;

  if (!user || !user.permissions.includes(requiredPermission)) {
    return <>{fallback}</>;
  }

  return <>{children}</>;
}
