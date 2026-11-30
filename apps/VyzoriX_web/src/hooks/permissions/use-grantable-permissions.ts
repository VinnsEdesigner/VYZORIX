import { usePermissionCatalog } from './use-permissions';

export interface GrantablePermission {
  action: string;
  scope: string;
  source: 'role' | 'grant' | 'delegation';
  expiresAt?: number;
}

// A member can grant what their role holds; without a dedicated backend endpoint
// this reflects the catalog's actions as role-derived grants.
export function useGrantablePermissions(organizationId: string | null | undefined, _userId: string) {
  const { catalog, isLoading, isError, error } = usePermissionCatalog(organizationId) as {
    catalog: { actions?: Array<{ action: string; scope: string }> } | undefined;
    isLoading: boolean;
    isError: boolean;
    error: unknown;
  };
  const permissions: GrantablePermission[] = (catalog?.actions ?? []).map((a) => ({
    action: a.action,
    scope: a.scope,
    source: 'role',
  }));
  return { permissions, isLoading, isError, error };
}
