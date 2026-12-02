import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import {
  Button,
  Icon,
  InfoBox,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useGetAuthMfaStatus } from '@/generated-rq/mfa/mfa-management';
import { formatDateTime } from '../profile-page';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';

export function MfaCard() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const status = useGetAuthMfaStatus({ query: { staleTime: 60_000, refetchOnWindowFocus: false } });
  const data = status.data;
  const enabled = Boolean(data?.mfa_enabled);
  const required = Boolean(data?.required_by_org || data?.required_for_instance_admin);
  const codesLeft = data?.backup_codes_remaining ?? 0;

  const go = (path: string) => void navigate({ to: path as never });

  return (
    <section className={styles.card}>
      <header className={styles.header}>
        <div className={styles.identity}>
          <span className={styles.icon}>
            <Icon name="shield" size="md" />
          </span>
          <div className={styles.identityText}>
            <h3 className={styles.title}>Two-factor authentication</h3>
            <span className={styles.statusLine}>
              <span className={enabled ? styles.on : styles.off}>{enabled ? 'On' : 'Off'}</span>
              <span className={required ? styles.badgeRequired : styles.badgeOptional}>
                {required ? 'Required' : 'Optional'}
              </span>
            </span>
          </div>
        </div>
        <div className={styles.actions}>
          {enabled ? (
            <>
              <Button variant="secondary" size="sm" onClick={() => go('/profile/security/mfa/regenerate')}>
                New backup codes
              </Button>
              <Button
                variant="secondary"
                size="sm"
                disabled={required}
                title={required ? 'Your organisation requires two-factor authentication.' : undefined}
                onClick={() => go('/profile/security/mfa/disable')}
              >
                Turn off
              </Button>
            </>
          ) : (
            <Button variant="primary" size="sm" onClick={() => go('/profile/security/mfa/setup')}>
              Set up two-factor
            </Button>
          )}
        </div>
      </header>

      {status.isLoading ? <LoadingPlaceholder text="Reading your MFA state…" /> : null}
      {status.isError ? (
        <ApiErrorSurface
          title="Could not read your MFA state"
          error={status.error}
          onRetry={() => void status.refetch()}
        />
      ) : null}

      {data ? (
        <div className={styles.details}>
          <p className={styles.description}>
            {enabled
              ? 'A 6-digit code from your authenticator app is asked for at every sign-in.'
              : 'Add a second step at sign-in. Off by default — turn it on whenever you want it.'}
          </p>
          {enabled ? (
            <dl className={styles.meta}>
              <div>
                <dt>Method</dt>
                <dd>Authenticator app (TOTP)</dd>
              </div>
              {data.enrolled_at ? (
                <div>
                  <dt>Enabled</dt>
                  <dd>{formatDateTime(data.enrolled_at)}</dd>
                </div>
              ) : null}
              {data.last_verified_at ? (
                <div>
                  <dt>Last verified</dt>
                  <dd>{formatDateTime(data.last_verified_at)}</dd>
                </div>
              ) : null}
              <div>
                <dt>Backup codes</dt>
                <dd className={codesLeft < 3 ? styles.warningText : undefined}>
                  {codesLeft} left
                </dd>
              </div>
            </dl>
          ) : null}
          {enabled && codesLeft < 3 ? (
            <InfoBox title="Few backup codes left">
              Generate a new set now. Each code works once if you lose your authenticator.
            </InfoBox>
          ) : null}
          {required ? (
            <InfoBox title="Required for your account">
              {data.required_for_instance_admin
                ? 'Instance administrators must use two-factor authentication. Set it up to keep deployment access.'
                : 'This organisation requires two-factor authentication before it opens a session.'}
            </InfoBox>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  card: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.lg,
  }),
  header: css({
    display: 'flex',
    alignItems: 'flex-start',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
  }),
  identity: css({ display: 'flex', gap: theme.spacing(1.5), alignItems: 'flex-start' }),
  icon: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 36,
    height: 36,
    borderRadius: theme.shape.radius.pill,
    background: theme.colors.primary.transparent,
    color: theme.colors.primary.main,
  }),
  identityText: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  title: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  statusLine: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  on: css({ color: theme.colors.success.text, fontWeight: theme.typography.fontWeightMedium }),
  off: css({ color: theme.colors.text.secondary, fontWeight: theme.typography.fontWeightMedium }),
  badgeOptional: css({
    padding: '1px 6px',
    borderRadius: theme.shape.radius.sm,
    border: `1px solid ${theme.colors.border.weak}`,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.size.xs,
  }),
  badgeRequired: css({
    padding: '1px 6px',
    borderRadius: theme.shape.radius.sm,
    border: `1px solid ${theme.colors.warning.text}`,
    color: theme.colors.warning.text,
    fontSize: theme.typography.size.xs,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  actions: css({ display: 'flex', gap: theme.spacing(1), flexWrap: 'wrap' }),
  details: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  description: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  meta: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(150px, 1fr))',
    gap: theme.spacing(1.5),
    margin: 0,
    '& dt': { color: theme.colors.text.secondary, fontSize: theme.typography.size.xs },
    '& dd': { margin: 0, color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize },
  }),
  warningText: css({ color: theme.colors.warning.text }),
});
