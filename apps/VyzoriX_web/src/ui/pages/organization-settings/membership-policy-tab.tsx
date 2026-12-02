import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import {
  Icon,
  InfoBox,
  LoadingPlaceholder,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { MEMBERSHIP_UI, useMembershipPolicy } from '@/hooks/organization';
import { PolicyLoadError } from './policy-surfaces';

function describe(key: string, value: ReturnType<typeof useMembershipPolicy>): string {
  switch (key) {
    case 'mfa_required':
      return value.mfaRequired ? 'Required' : 'Not required';
    case 'invitation_expiry_days':
      return `${value.invitationExpiryDays} day${value.invitationExpiryDays === 1 ? '' : 's'}`;
    case 'allowed_invitation_domains':
      return value.allowedInvitationDomains.length === 0
        ? 'Any domain'
        : value.allowedInvitationDomains.join(', ');
    case 'auto_suspend_after':
      return `After ${value.autoSuspendAfter} failure${value.autoSuspendAfter === 1 ? '' : 's'}`;
    default:
      return '';
  }
}

function getStyles(theme: VyzorixTheme) {
  return {
    panel: css({
      display: 'flex',
      flexDirection: 'column',
      gap: theme.spacing(1),
      padding: theme.spacing(2.5),
      background: theme.colors.background.primary,
      borderRadius: theme.shape.radius.lg,
    }),
    panelTitle: css({
      margin: 0,
      fontSize: theme.typography.h6.fontSize,
      fontWeight: theme.typography.fontWeightMedium,
    }),
    rows: css({ display: 'flex', flexDirection: 'column' }),
    row: css({
      display: 'flex',
      alignItems: 'center',
      gap: theme.spacing(1.5),
      padding: theme.spacing(1.75, 1.5),
      borderRadius: theme.shape.radius.default,
      textDecoration: 'none',
      color: 'inherit',
      '&:hover': { background: theme.colors.action.hover },
      '&:focus-visible': { outline: `2px solid ${theme.colors.primary.main}`, outlineOffset: -2 },
    }),
    info: css({
      display: 'flex',
      flexDirection: 'column',
      gap: theme.spacing(0.25),
      flex: 1,
      minWidth: 0,
    }),
    summary: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    status: css({
      flexShrink: 0,
      color: theme.colors.text.secondary,
      fontSize: theme.typography.sm.fontSize,
      whiteSpace: 'nowrap',
      maxWidth: '40%',
      overflow: 'hidden',
      textOverflow: 'ellipsis',
    }),
    chevron: css({ flexShrink: 0, color: theme.colors.text.disabled, display: 'inline-flex' }),
  };
}

export function MembershipPolicyTab() {
  const styles = useStyles2(getStyles);
  const policy = useMembershipPolicy();
  const { can, isLoading: capsLoading } = useCapabilities();

  const canWrite = can('settings.write', 'org:*');
  const readOnly = !capsLoading && !canWrite;

  if (policy.isLoading) return <LoadingPlaceholder text="Loading the membership policy…" />;
  if (policy.isError)
    return <PolicyLoadError subject="membership policy" error={policy.error} onRetry={() => void policy.refetch()} />;

  return (
    <>
      {readOnly ? (
        <InfoBox title="Read only">
          You can see the rules this organisation applies to its members.
        </InfoBox>
      ) : null}

      <section className={styles.panel}>
        <h3 className={styles.panelTitle}>Membership</h3>
        <div className={styles.rows}>
          {MEMBERSHIP_UI.map((entry) => (
            <Link
              key={entry.key}
              to="/settings/membership/$key"
              params={{ key: entry.key }}
              className={styles.row}
            >
              <span className={styles.info}>
                <Text weight="medium">{entry.title}</Text>
                <span className={styles.summary}>{entry.summary}</span>
              </span>
              <span className={styles.status}>{describe(entry.key, policy)}</span>
              <span className={styles.chevron}>
                <Icon name="chevron-right" size="lg" />
              </span>
            </Link>
          ))}
        </div>
      </section>
    </>
  );
}