import { useCurrentOrganizationId } from '@/hooks/_shared';
import { usePermissionsLocalSync } from '@/hooks/permissions';
import { useVyzorTranslation } from '@/hooks/i18n';
import { Page } from '@/ui/components/layout';
import { CapabilityGate } from '@/ui/components/shared/capability-gate';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { MembersTab } from './members-tab';

export type PermissionsTab = 'members';

export function isPermissionsTab(value: string | undefined): value is PermissionsTab {
  return value === 'members';
}

export function PermissionsPage({ tab }: { tab: PermissionsTab }) {
  const organizationId = useCurrentOrganizationId();
  const { t } = useVyzorTranslation();

  // Keeps the permission catalog, members and elevations warm in the local store so the
  // permissions surfaces paint instantly on the next visit (and offline).
  usePermissionsLocalSync(organizationId);

  return (
    <Page
      title={t('permissions.title', { defaultValue: 'Permissions' })}
      subTitle={t('permissions.subtitle.members', {
        defaultValue: 'Who is in this organisation and what role they hold',
      })}
    >
      {!organizationId ? (
        <EmptySurface
          illustration="access"
          title={t('permissions.selectOrg.title', { defaultValue: 'Select an organisation' })}
          detail={t('permissions.selectOrg', { defaultValue: 'Select an organisation to manage permissions.' })}
        />
      ) : (
        <CapabilityGate anyOf={['members.read']}>
          {tab === 'members' ? <MembersTab organizationId={organizationId} /> : null}
        </CapabilityGate>
      )}
    </Page>
  );
}
