"use client";

import { ReactNode } from "react";
import { Permission } from "../domain/user.entity";
import { useAuthContext } from "../context/auth-context";

interface PermissionGateProps {
  permission: Permission;
  children: ReactNode;
  fallback?: ReactNode;
}

export function PermissionGate({
  permission,
  children,
  fallback = null,
}: PermissionGateProps) {
  const { user, loading, hasPermission } = useAuthContext();

  if (loading) return null;

  if (!user || !hasPermission(permission)) {
    return <>{fallback}</>;
  }

  return <>{children}</>;
}
