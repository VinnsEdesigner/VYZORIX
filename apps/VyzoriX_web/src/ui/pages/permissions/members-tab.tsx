import { useMemo, useState } from 'react';
import { css, cx } from '@emotion/css';
import {
  Button,
  Card,
  IconButton,
  LoadingPlaceholder,
  Menu,
  type MenuItem,
  RadioButtonGroup,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCurrentUser } from '@/hooks/_shared';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useDebounce } from '@/hooks/_shared/use-debounce';
import { useOrganizationInvitations, useOrganizationMembers } from '@/hooks/organization';
import {
  PERMISSION_ROLES,
  canManageRole,
  isSelf,
  roleLabelKey,
  type OrganizationMember,
  type PermissionRole,
} from '@/hooks/permissions';
import { usePreferencesFormat } from '@/hooks/preferences';
import { useVyzorTranslation } from '@/hooks/i18n';
import { SearchInput } from '@/ui/components/shared/search-input';
import { PermissionButton } from '@/ui/components/shared/permission-action';
import { InviteMemberModal } from '@/ui/components/shared/invite-member-modal';
import { filterTableStyles } from '@/ui/components/shared/table';
import { UserAvatar } from '@/ui/components/shared/user-avatar';
import { EmptySurface, StatusSurface } from '@/ui/components/shared/surface-state';
import { ChangeRoleDialog } from './change-role-dialog';
import { GrantElevationDialog } from './grant-elevation-dialog';
import { MemberGrantableDialog } from './member-grantable-dialog';
import { StatePill } from './state-pill';
import { TemporaryAccessCard } from './temporary-access-card';

type RoleFilter = 'all' | PermissionRole;
type StatusFilter = 'all' | 'active' | 'suspended';
type Member = OrganizationMember;

export function MembersTab({ organizationId }: { organizationId: string }) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const capabilities = useCapabilities();
  const currentUser = useCurrentUser();
  const { t } = useVyzorTranslation();
  const { formatTimestamp } = usePreferencesFormat();
  const membersQuery = useOrganizationMembers(organizationId);
  const invitationsQuery = useOrganizationInvitations(organizationId, 'pending');

  const [search, setSearch] = useState('');
  const [roleFilter, setRoleFilter] = useState<RoleFilter>('all');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [inviteOpen, setInviteOpen] = useState(false);
  const [roleMember, setRoleMember] = useState<Member | null>(null);
  const [grantOpen, setGrantOpen] = useState(false);
  const [grantTarget, setGrantTarget] = useState<Member | null>(null);
  const [grantableView, setGrantableView] = useState<Member | null>(null);
  const debouncedSearch = useDebounce(search, 300);

  const members = membersQuery.data?.members ?? [];
  const filtered = useMemo(() => {
    const query = debouncedSearch.trim().toLowerCase();
    return members.filter((member) => {
      if (roleFilter !== 'all' && member.role !== roleFilter) return false;
      if (statusFilter !== 'all' && member.status !== statusFilter) return false;
      if (!query) return true;
      return `${member.user_name ?? ''} ${member.user_email ?? ''}`.toLowerCase().includes(query);
    });
  }, [debouncedSearch, members, roleFilter, statusFilter]);

  const active = members.filter((member) => member.status === 'active').length;
  const admins = members.filter((member) => member.role === 'admin' || member.role === 'super_admin').length;
  const pendingInvites = invitationsQuery.data?.invitations?.length ?? 0;
  const withoutMfa = members.filter((member) => member.status === 'active' && !member.mfa_enabled).length;

  const labelFor = (member: Member) =>
    member.user_name || member.user_email || member.id || t('permissions.memberFallback', { defaultValue: 'member' });

  const roleOptions = [
    { value: 'all', label: t('permissions.filter.all', { defaultValue: 'All' }) },
    ...PERMISSION_ROLES.map((role) => ({
      value: role,
      label: t(roleLabelKey(role), { defaultValue: role.replace('_', ' ') }),
    })),
  ];
  const statusOptions = [
    { value: 'all', label: t('permissions.filter.all', { defaultValue: 'All' }) },
    { value: 'active', label: t('permissions.status.active', { defaultValue: 'Active' }) },
    { value: 'suspended', label: t('permissions.status.suspended', { defaultValue: 'Suspended' }) },
  ];

  return (
    <div className={styles.tab}>
      <div className={styles.stats}>
        <Stat
          label={t('permissions.stat.active', { defaultValue: 'Active members' })}
          value={active}
          hint={t('permissions.stat.ofTotal', { defaultValue: 'of {{total}} in this org', total: members.length })}
        />
        <Stat
          label={t('permissions.stat.admins', { defaultValue: 'Admins' })}
          value={admins}
          hint={t('permissions.stat.adminsHint', { defaultValue: 'admin or super admin' })}
        />
        <Stat
          label={t('permissions.stat.pendingInvites', { defaultValue: 'Pending invites' })}
          value={pendingInvites}
          hint={t('permissions.stat.pendingHint', { defaultValue: 'awaiting acceptance' })}
        />
        <Stat
          label={t('permissions.stat.withoutMfa', { defaultValue: 'Without MFA' })}
          value={withoutMfa}
          hint={t('permissions.stat.mfaHint', { defaultValue: 'active members, MFA off' })}
        />
      </div>

      <Card heading={t('permissions.members.title', { defaultValue: 'Members' })}>
        <div className={table.actionBar}>
          <div className={styles.search}>
            <SearchInput
              value={search}
              onChange={setSearch}
              placeholder={t('permissions.filter.search', { defaultValue: 'Filter by name or email' })}
            />
          </div>
          <RadioButtonGroup
            aria-label={t('permissions.filter.role', { defaultValue: 'Role' })}
            options={roleOptions}
            value={roleFilter}
            onChange={(value) => setRoleFilter(value as RoleFilter)}
          />
          <RadioButtonGroup
            aria-label={t('permissions.filter.status', { defaultValue: 'Status' })}
            options={statusOptions}
            value={statusFilter}
            onChange={(value) => setStatusFilter(value as StatusFilter)}
          />
          <span className={table.actionBarSpacer} />
          <Text color="secondary" variant="sm">
            {t('permissions.members.count', {
              defaultValue: '{{shown}} of {{total}} members',
              shown: filtered.length,
              total: members.length,
            })}
          </Text>
          <PermissionButton action="members.write" variant="primary" size="sm" onClick={() => setInviteOpen(true)}>
            {t('permissions.members.invite', { defaultValue: 'Invite member' })}
          </PermissionButton>
        </div>

        {membersQuery.isLoading ? (
          <LoadingPlaceholder text={t('permissions.members.loading', { defaultValue: 'Loading members…' })} />
        ) : null}
        {membersQuery.isError ? (
          <StatusSurface
            icon="alert-triangle"
            tone="error"
            title={t('permissions.members.error', { defaultValue: 'Could not load members.' })}
            actions={
              <Button variant="secondary" size="sm" onClick={() => void membersQuery.refetch()}>
                {t('permissions.retry', { defaultValue: 'Retry' })}
              </Button>
            }
          />
        ) : null}
        {!membersQuery.isLoading && !membersQuery.isError && filtered.length === 0 ? (
          <EmptySurface
            illustration="members"
            title={t('permissions.members.empty', { defaultValue: 'No members match these filters.' })}
            detail={t('permissions.members.emptyHint', { defaultValue: 'Adjust the filters, or invite someone new.' })}
          />
        ) : null}
        {!membersQuery.isLoading && !membersQuery.isError && filtered.length > 0 ? (
          <div className={table.wrapper}>
            <table className={table.table}>
              <thead>
                <tr>
                  <th className={cx(table.headCell, styles.compactCell)}>{t('permissions.members.member', { defaultValue: 'Member' })}</th>
                  <th className={cx(table.headCell, styles.compactCell)}>{t('permissions.members.role', { defaultValue: 'Role' })}</th>
                  <th className={cx(table.headCell, styles.compactCell)}>{t('permissions.members.status', { defaultValue: 'Status' })}</th>
                  <th className={cx(table.headCell, styles.compactCell)} />
                </tr>
              </thead>
              <tbody>
                {filtered.map((member) => {
                  const target = isSelf(currentUser.id, member.user_id);
                  const manageable = canManageRole(capabilities.myRole, member.role) && !target;
                  const menuItems: MenuItem[] = [
                    {
                      label: t('permissions.members.mfa', { defaultValue: 'MFA' }),
                      icon: 'shield',
                      value: member.mfa_enabled
                        ? t('permissions.mfa.on', { defaultValue: 'On' })
                        : t('permissions.mfa.off', { defaultValue: 'Off' }),
                    },
                    {
                      label: t('permissions.members.lastLogin', { defaultValue: 'Last login' }),
                      icon: 'clock',
                      value: formatTimestamp(member.last_seen),
                    },
                  ];
                  if (capabilities.can('members.read')) {
                    menuItems.push({
                      label: t('permissions.grantable.menu', { defaultValue: 'View permissions' }),
                      icon: 'shield',
                      onClick: () => setGrantableView(member),
                    });
                  }
                  if (manageable && capabilities.can('members.write')) {
                    menuItems.push({
                      label: t('permissions.elevations.menu', { defaultValue: 'Grant temporary access' }),
                      icon: 'clock',
                      onClick: () => {
                        setGrantTarget(member);
                        setGrantOpen(true);
                      },
                    });
                  }
                  return (
                    <tr key={member.id}>
                      <td className={cx(table.cell, styles.compactCell)}>
                        <span className={styles.member}>
                          <UserAvatar name={member.user_name} email={member.user_email} src={member.avatar_url} size={24} />
                          <span className={styles.memberText}>
                            <Text element="span" weight="medium" truncate>
                              {member.user_name || member.user_email || member.id}
                            </Text>
                          </span>
                        </span>
                      </td>
                      <td className={cx(table.cell, styles.compactCell)}>
                        <StatePill
                          label={t(roleLabelKey(member.role ?? ''), { defaultValue: (member.role ?? '—').replace('_', ' ') })}
                        />
                      </td>
                      <td className={cx(table.cell, styles.compactCell)}>
                        <StatePill
                          label={t(`permissions.status.${member.status ?? 'unknown'}`, { defaultValue: member.status ?? '—' })}
                        />
                      </td>
                      <td className={cx(table.cell, styles.compactCell)}>
                        <div className={cx(table.actions, styles.rowActions)}>
                          <Button
                            variant="secondary"
                            fill="text"
                            size="sm"
                            disabled={!capabilities.can('members.write') || !manageable}
                            title={!manageable ? t('permissions.members.notManageable', { defaultValue: 'You cannot change this member' }) : undefined}
                            onClick={() => setRoleMember(member)}
                          >
                            {t('permissions.members.changeRole', { defaultValue: 'Change role' })}
                          </Button>
                          <Menu items={menuItems}>
                            <IconButton
                              name="more-horizontal"
                              aria-label={t('permissions.members.details', {
                                defaultValue: 'Details for {{name}}',
                                name: labelFor(member),
                              })}
                              variant="secondary"
                              fill="text"
                              size="sm"
                            />
                          </Menu>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        ) : null}
      </Card>

      <TemporaryAccessCard
        organizationId={organizationId}
        members={members}
        onGrant={() => {
          setGrantTarget(null);
          setGrantOpen(true);
        }}
      />

      {inviteOpen ? <InviteMemberModal organizationId={organizationId} onDismiss={() => setInviteOpen(false)} /> : null}

      {roleMember ? (
        <ChangeRoleDialog
          organizationId={organizationId}
          memberId={roleMember.id ?? ''}
          memberLabel={labelFor(roleMember)}
          currentRole={roleMember.role ?? ''}
          actorRole={capabilities.myRole}
          onDismiss={() => setRoleMember(null)}
        />
      ) : null}

      {grantOpen ? (
        <GrantElevationDialog
          organizationId={organizationId}
          members={members}
          initialUserId={grantTarget?.user_id}
          onDismiss={() => setGrantOpen(false)}
        />
      ) : null}

      {grantableView ? (
        <MemberGrantableDialog
          organizationId={organizationId}
          member={grantableView}
          onDismiss={() => setGrantableView(null)}
        />
      ) : null}
    </div>
  );
}

function Stat({ label, value, hint }: { label: string; value: number; hint: string }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.stat}>
      <span className={styles.statValue}>{value}</span>
      <span className={styles.statLabel}>{label}</span>
      <span className={styles.statHint}>{hint}</span>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  tab: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  stats: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(150px, 1fr))',
    gap: theme.spacing(2),
  }),
  stat: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    padding: theme.spacing(1.5),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
  }),
  statValue: css({
    fontSize: theme.typography.xxl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
    lineHeight: 1.1,
  }),
  statLabel: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.primary }),
  statHint: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  search: css({ flex: '0 1 320px', minWidth: 220 }),
  member: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  memberText: css({
    display: 'flex',
    flexDirection: 'column',
    minWidth: 0,
    maxWidth: 220,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    [theme.breakpoints.down('sm')]: { maxWidth: 84 },
  }),
  compactCell: css({
    [theme.breakpoints.down('sm')]: { padding: `2px ${theme.spacing(0.5)}` },
  }),
  rowActions: css({
    [theme.breakpoints.down('sm')]: { gap: theme.spacing(0.5) },
  }),
});
