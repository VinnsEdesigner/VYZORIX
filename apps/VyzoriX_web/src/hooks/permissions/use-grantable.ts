import { useGetOrganizationsIdGrantable } from '@/generated-rq/members/organization-members';

export type GrantableSource = 'role' | 'grant' | 'delegation';

export interface GrantableView {
  action: string;
  scope: string;
  source: GrantableSource;
  expiresAt: number | null;
}

function sourceOf(value: string | undefined): GrantableSource {
  if (value === 'grant' || value === 'delegation') return value;

  return 'role';
}

export function useGrantablePermissions(
  organizationId: string | null | undefined,
  userId: string | null | undefined,
) {
  const params = userId ? { user_id: userId } : undefined;
  const query = useGetOrganizationsIdGrantable(organizationId ?? '', params, {
    query: {
      enabled: Boolean(organizationId) && Boolean(userId),

      staleTime: 0,
      refetchOnMount: 'always',
    },
  });

  const permissions: GrantableView[] = (query.data?.permissions ?? [])
    .filter((permission) => Boolean(permission.action && permission.scope))
    .map((permission) => ({
      action: permission.action ?? '',
      scope: permission.scope ?? '',
      source: sourceOf(permission.source),
      expiresAt: permission.expires_at ?? null,
    }));

  return { ...query, permissions };
}
