import { css } from '@emotion/css';
import {
  Button,
  EmptyState,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { StatusBadge } from '@/ui/components/shared/status-badge';
import { ApiErrorSurface, isMfaRequiredError } from '@/ui/components/shared/api-error-surface';
import { MfaRequiredSurface } from '@/ui/components/shared/mfa-required-surface';
import { UserAvatar } from '@/ui/components/shared/user-avatar';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useAdminUser } from '@/hooks/admin';
import { MemberActionsPanel } from './member-actions';
import { formatDate, formatDateTime } from '@/ui/pages/profile/profile-page';

export interface AdminUserDetailPageProps {
  userId: string;
  onBack: () => void;
}

export function AdminUserDetailPage({ userId, onBack }: AdminUserDetailPageProps) {
  const styles = useStyles2(getStyles);
  const user = useAdminUser(userId);
  const capabilities = useCapabilities();

  if (user.isLoading) {
    return (
      <Page title="Member" subTitle="Their membership in this organisation">
        <LoadingPlaceholder text="Loading member…" />
      </Page>
    );
  }

  if (user.isError) {
    return (
      <Page title="Member" subTitle="Their membership in this organisation">
        {isMfaRequiredError(user.error) ? (
          <MfaRequiredSurface />
        ) : (
          <ApiErrorSurface
            title="Could not load this member"
            error={user.error}
            onRetry={() => void user.refetch()}
          />
        )}
      </Page>
    );
  }

  if (!user.data) {
    return (
      <Page title="Member" subTitle="Their membership in this organisation">
        <EmptyState icon="alert-triangle" message="This person is not a member of this organisation.">
          <Button variant="secondary" onClick={onBack}>
            Back to users
          </Button>
        </EmptyState>
      </Page>
    );
  }

  const data = user.data;
  const displayName = data.name || data.email || 'Member';

  return (
    <Page
      title={displayName}
      subTitle="Their membership in this organisation"
      actions={
        <Button variant="secondary" onClick={onBack}>
          Back to users
        </Button>
      }
    >
      <div className={styles.stack}>
        <div className={styles.identity}>
          <UserAvatar name={data.name} email={data.email} src={data.avatar_url} size={72} expandable />
          <div>
            <div className={styles.name}>{displayName}</div>
            {data.email ? <div className={styles.email}>{data.email}</div> : null}
          </div>
        </div>

        <div>
          <h3 className={styles.pageHeading}>Membership</h3>
          <table className={styles.filterTable}>
            <tbody>
              <tr>
                <td className={styles.labelCell}>Role</td>
                <td className={styles.valueCell}>
                  <StatusBadge
                    label={(data.role ?? '—').replace(/_/g, ' ')}
                    icon={data.role === 'super_admin' ? 'shield' : undefined}
                  />
                </td>
              </tr>
              <tr>
                <td className={styles.labelCell}>Status</td>
                <td className={styles.valueCell}>
                  <StatusBadge label={statusLabel(data.status)} />
                </td>
              </tr>
              <tr>
                <td className={styles.labelCell}>Joined</td>
                <td className={styles.valueCell}>{formatDate(data.joined_at)}</td>
              </tr>
              <tr>
                <td className={styles.labelCell}>Last seen</td>
                <td className={styles.valueCell}>{formatDateTime(data.last_seen_at)}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <MembershipActions
          userId={userId}
          status={data.status}
          targetRole={data.role}
          capabilities={capabilities}
        />
      </div>
    </Page>
  );
}

function statusLabel(status: string | undefined): string {
  if (status === 'active') return 'Active';
  if (status === 'suspended') return 'Suspended';
  return status ?? '—';
}

function MembershipActions({
  userId,
  status,
  targetRole,
  capabilities,
}: {
  userId: string;
  status: string | undefined;
  targetRole: string | undefined;
  capabilities: ReturnType<typeof useCapabilities>;
}) {
  const styles = useStyles2(getStyles);

  if (!capabilities.canManageMember(targetRole)) {
    return (
      <div>
        <h3 className={styles.pageHeading}>Membership actions</h3>
        <p className={styles.hint}>
          {capabilities.can('members.write')
            ? 'You cannot change a member with an equal or higher role.'
            : 'You do not have permission to manage members of this organisation.'}
        </p>
      </div>
    );
  }

  return (
    <div>
      <h3 className={styles.pageHeading}>Membership actions</h3>
      <MemberActionsPanel userId={userId} status={status ?? 'active'} />
      <p className={styles.hint}>
        Each action opens its own page so you can give a reason. The member is notified, and told why.
      </p>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(3) }),

  identity: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(2),
  }),
  name: css({
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  email: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),

  pageHeading: css({
    margin: `0 0 ${theme.spacing(2)}`,
    fontSize: theme.typography.h4.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),

  filterTable: css({
    width: '100%',
    borderCollapse: 'separate',
    'tbody tr:nth-of-type(odd)': {
      background: theme.colors.emphasize(theme.colors.background.primary, 0.02),
    },
    '& td': {
      padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
      height: 30,
      lineHeight: '30px',
      verticalAlign: 'middle',
      fontSize: theme.typography.sm.fontSize,
    },
  }),
  labelCell: css({
    width: 240,
    color: theme.colors.text.secondary,
    fontWeight: theme.typography.fontWeightMedium,
    whiteSpace: 'nowrap',
  }),
  valueCell: css({ color: theme.colors.text.primary }),
  buttonRow: css({ display: 'flex', gap: theme.spacing(1), flexWrap: 'wrap' }),
  hint: css({
    margin: `${theme.spacing(1.5)} 0 0`,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
});
