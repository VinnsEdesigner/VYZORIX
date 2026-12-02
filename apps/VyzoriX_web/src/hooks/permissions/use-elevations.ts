import { useQueryClient } from '@tanstack/react-query';
import {
  getGetOrganizationsIdElevationsQueryKey,
  useDeleteOrganizationsIdElevationsElevationId,
  useGetOrganizationsIdElevations,
  usePostOrganizationsIdElevations,
} from '@/generated-rq/members/organization-members';
import type { Elevation, GrantElevationRequest } from '@vyzorix/api-client';

export interface ElevationView {
  id: string;
  userId: string;
  action: string;
  scope: string;
  grantedBy: string;
  grantedAt: number;
  expiresAt: number;
  reason: string;
  revokedAt: number | null;
  delegable: boolean;
}

export interface GrantElevationInput {
  userId: string;
  action: string;
  scope: string;
  ttlMinutes: number;
  reason?: string;
  delegable?: boolean;
}

function toView(e: Elevation): ElevationView | null {
  if (!e.id || !e.user_id || !e.action || !e.scope) return null;

  return {
    id: e.id,
    userId: e.user_id,
    action: e.action,
    scope: e.scope,
    grantedBy: e.granted_by ?? '',
    grantedAt: e.granted_at ?? 0,
    expiresAt: e.expires_at ?? 0,
    reason: e.reason ?? '',
    revokedAt: e.revoked_at ?? null,
    delegable: e.delegable ?? false,
  };
}

export function useElevations(organizationId: string | null | undefined) {
  const query = useGetOrganizationsIdElevations(organizationId ?? '', undefined, {
    query: { enabled: Boolean(organizationId) },
  });

  const elevations = (query.data?.elevations ?? [])
    .map(toView)
    .filter((e): e is ElevationView => e !== null);

  return { ...query, elevations };
}

function invalidate(queryClient: ReturnType<typeof useQueryClient>, organizationId: string) {
  void queryClient.invalidateQueries({
    queryKey: getGetOrganizationsIdElevationsQueryKey(organizationId, undefined),
  });

  void queryClient.invalidateQueries({
    predicate: (query) =>
      query.queryKey.some(
        (part) => typeof part === 'string' && part.includes(`/organizations/${organizationId}/grantable`),
      ),
  });
}

export function useGrantElevation(organizationId: string | null | undefined) {
  const queryClient = useQueryClient();
  const mutation = usePostOrganizationsIdElevations({
    mutation: {
      onSuccess: () => {
        if (organizationId) invalidate(queryClient, organizationId);
      },
    },
  });

  const grant = (input: GrantElevationInput) => {
    if (!organizationId) throw new Error('organization required');
    const data: GrantElevationRequest = {
      user_id: input.userId,
      action: input.action,
      scope: input.scope,
      ttl_minutes: input.ttlMinutes,
      ...(input.reason ? { reason: input.reason } : {}),
      ...(input.delegable ? { delegable: true } : {}),
    };

    return mutation.mutateAsync({ id: organizationId, data });
  };

  return { ...mutation, grant };
}

export function useRevokeElevation(organizationId: string | null | undefined) {
  const queryClient = useQueryClient();
  const mutation = useDeleteOrganizationsIdElevationsElevationId({
    mutation: {
      onSuccess: () => {
        if (organizationId) invalidate(queryClient, organizationId);
      },
    },
  });

  const revoke = (elevationId: string) => {
    if (!organizationId) throw new Error('organization required');

    return mutation.mutateAsync({ id: organizationId, elevationId });
  };

  return { ...mutation, revoke };
}
