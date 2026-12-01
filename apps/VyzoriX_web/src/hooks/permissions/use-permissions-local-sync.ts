import { useEffect } from 'react';
import { useLocalStore } from '@/hooks/_shared/use-local-store';
import { useOrganizationMembers } from '@/hooks/organization';
import { usePermissionCatalog } from './use-permissions';
import { useElevations } from './use-elevations';

export function usePermissionsLocalSync(organizationId: string | null | undefined) {
  const store = useLocalStore();
  const catalog = usePermissionCatalog(organizationId);
  const members = useOrganizationMembers(organizationId ?? undefined);
  const elevations = useElevations(organizationId);

  useEffect(() => {
    if (!store || !organizationId) return;

    const fetchedAt = Date.now();
    const run = async () => {
      await store.open();
      if (!store.isWriter()) return;

      const data = catalog.catalog;
      if (data) {
        await store.upsert('permission_catalog', [
          { organization_id: organizationId, fetched_at: fetchedAt, catalog: JSON.stringify(data) },
        ]);
        await store.upsert(
          'permission_actions',
          data.actions.map((action) => ({
            key: `${organizationId}:${action.action}`,
            organization_id: organizationId,
            action: action.action,
            scope: action.scope,
            access: action.access,
            fetched_at: fetchedAt,
          })),
        );
        await store.upsert(
          'permission_roles',
          data.roles.map((role, rank) => ({
            key: `${organizationId}:${role}`,
            organization_id: organizationId,
            role,
            rank,
            fetched_at: fetchedAt,
          })),
        );
        await store.upsert(
          'permission_role_defaults',
          data.roleDefaults.flatMap((defaults) =>
            defaults.grants.map((grant) => ({
              key: `${organizationId}:${defaults.role}:${grant.action}:${grant.scope}`,
              organization_id: organizationId,
              role: defaults.role,
              action: grant.action,
              scope: grant.scope,
              fetched_at: fetchedAt,
            })),
          ),
        );
        await store.upsert(
          'permission_action_sets',
          data.actionSets.map((set) => ({
            key: `${organizationId}:${set.action}`,
            organization_id: organizationId,
            set_action: set.action,
            fetched_at: fetchedAt,
          })),
        );
      }

      await store.upsert(
        'permission_members',
        (members.data?.members ?? []).map((member) => ({
          key: `${organizationId}:${member.user_id ?? member.id ?? ''}`,
          organization_id: organizationId,
          user_id: member.user_id ?? '',
          role: member.role ?? '',
          status: member.status ?? '',
          fetched_at: fetchedAt,
        })),
      );

      await store.upsert(
        'permission_elevations',
        (elevations.elevations ?? []).map((elevation) => ({
          id: elevation.id,
          organization_id: organizationId,
          user_id: elevation.userId,
          action: elevation.action,
          scope: elevation.scope,
          expires_at: elevation.expiresAt,
          revoked_at: elevation.revokedAt ?? 0,
          delegable: elevation.delegable ? 1 : 0,
          fetched_at: fetchedAt,
        })),
      );
    };

    void run();
  }, [store, organizationId, catalog.catalog, members.data, elevations.elevations]);
}
