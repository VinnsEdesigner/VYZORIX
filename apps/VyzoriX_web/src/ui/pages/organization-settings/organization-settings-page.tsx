import { css } from '@emotion/css';
import { useMemo } from 'react';
import { EmptyState, Tabs, Tag, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { useOrganization } from '@/hooks/organization';
import { CapabilityPolicyTab } from './capability-policy-tab';
import { MembershipPolicyTab } from './membership-policy-tab';
import { RetentionPolicyTab } from './retention-policy-tab';
import { NotificationPolicyTab } from './notification-policy-tab';
import { PreferencesPolicyTab } from './preferences-policy-tab';
import { OrganizationDestructiveZone } from './organization-destructive-zone';
import { BUILT_SETTINGS_TABS, SETTINGS_TABS, placeholderFor, type SettingsTab } from './settings-tabs';

function getStyles(theme: VyzorixTheme) {
  return {
    tabs: css({
      marginBottom: theme.spacing(2),
      flexWrap: 'nowrap',
      overflowX: 'auto',
      scrollbarWidth: 'thin',
      WebkitOverflowScrolling: 'touch',
      '& > button': { flexShrink: 0, whiteSpace: 'nowrap' },
    }),
    heading: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), minWidth: 0 }),
    name: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
    stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(4) }),
  };
}

export interface OrganizationSettingsPageProps {
  tab: SettingsTab;
  onTabChange: (tab: SettingsTab) => void;
}

function OrganizationSettingsPage({ tab, onTabChange }: OrganizationSettingsPageProps) {
  const styles = useStyles2(getStyles);
  const organizationId = useCurrentOrganizationId();
  const organization = useOrganization(organizationId ?? undefined);

  const name = organization.data?.name?.trim() || 'This organisation';
  const lifecycle = organization.data?.lifecycle ?? 'active';

  const title = useMemo(
    () => (
      <span className={styles.heading}>
        <span className={styles.name}>{name}</span>
        {lifecycle === 'inactive' ? <Tag name="Paused" /> : null}
        {lifecycle === 'archived' ? <Tag name="Deleted" /> : null}
      </span>
    ),
    [name, lifecycle, styles.heading, styles.name],
  );

  return (
    <Page
      title={title}
      subTitle="Settings for this organisation that its members inherit or must follow. A member sees the rules that apply to them; changing them requires the settings.write permission."
    >
      <Tabs
        aria-label="Organisation settings"
        tabs={SETTINGS_TABS.map((entry) => ({ value: entry.value, label: entry.label }))}
        value={tab}
        onChange={onTabChange}
        className={styles.tabs}
      />

      <div className={styles.stack}>
        {tab === 'preferences' ? <PreferencesPolicyTab /> : null}
        {tab === 'capabilities' ? <CapabilityPolicyTab /> : null}
        {tab === 'membership' ? <MembershipPolicyTab /> : null}
        {tab === 'retention' ? <RetentionPolicyTab /> : null}
        {tab === 'notifications' ? <NotificationPolicyTab /> : null}

        {!BUILT_SETTINGS_TABS.has(tab) ? <EmptyState message={placeholderFor(tab)} icon="cog" /> : null}

        {organizationId ? (
          <OrganizationDestructiveZone
            organizationId={organizationId}
            organizationName={name}
            lifecycle={lifecycle}
            onDeleted={() => {
              window.location.assign('/');
            }}
          />
        ) : null}
      </div>
    </Page>
  );
}

export { OrganizationSettingsPage };
