import { useAuthStore } from '@/stores';
import { useGetMeCapabilities } from '@/generated-rq/me/me';

export const ORG_ROLE_LEVEL: Record<string, number> = {
  viewer: 1,
  operator: 2,
  admin: 3,
  super_admin: 4,
};

export interface Capabilities {
  grants: ReadonlySet<string>;
  myRole: string | undefined;

  instanceRole: string | undefined;

  isInstanceAdmin: boolean;

  hasInstanceAccess: boolean;
  can: (action: string, scope?: string) => boolean;
  canAny: (actions: string[], scope?: string) => boolean;
  canManageMember: (targetRole: string | undefined) => boolean;
  isLoading: boolean;
  isError: boolean;
  refetch: () => void;
}

function matchesGrant(grant: string, action: string, scope: string): boolean {
  const separator = grant.indexOf(':');
  if (separator < 0) return false;

  const grantAction = grant.slice(0, separator);
  const grantScope = grant.slice(separator + 1);
  if (grantAction !== action || !grantScope) return false;
  if (grantScope === scope) return true;

  return grantScope.endsWith('*') && scope.startsWith(grantScope.slice(0, -1));
}

export function useCapabilities(): Capabilities {
  const query = useGetMeCapabilities();
  const organizationId = useAuthStore((s) => s.organizationId);
  const myRole = useAuthStore(
    (s) => s.user?.organizations?.find((org) => org.id === organizationId)?.role,
  );

  const grants = new Set<string>([
    ...(query.data?.personal ?? []),
    ...(query.data?.instance ?? []),
    ...(query.data?.org ?? []),
  ]);

  const instanceRole = query.data?.instance_role;
  const isInstanceAdmin = instanceRole === 'instance_admin';
  const hasInstanceAccess = instanceRole === 'instance_admin' || instanceRole === 'instance_viewer';

  const can = (action: string, scope = 'org:*') => {
    for (const grant of grants) {
      if (matchesGrant(grant, action, scope)) return true;
    }
    return false;
  };

  const canAny = (actions: string[], scope = 'org:*') => actions.some((action) => can(action, scope));

  const canAny = (actions: string[], scope = 'org:*') => actions.some((action) => can(action, scope));

  const canManageMember = (targetRole: string | undefined) => {
    if (!can('members.write')) return false;
    const mine = ORG_ROLE_LEVEL[myRole ?? ''] ?? 0;
    const theirs = ORG_ROLE_LEVEL[targetRole ?? ''] ?? 0;
    return mine > theirs;
  };

  return {
    grants,
    myRole,
    instanceRole,
    isInstanceAdmin,
    hasInstanceAccess,
    can,
    canAny,
    canManageMember,
    isLoading: query.isLoading,
    isError: query.isError,
    refetch: () => {
      void query.refetch();
    },
  };
}
