import { useState } from 'react';
import { css } from '@emotion/css';
import {
  Alert,
  Button,
  Field,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import {
  useGetAuthMfaStatus,
  usePostAuthMfaDisable,
  usePostAuthMfaEnroll,
  usePostAuthMfaRegenerateBackupCodes,
  usePostAuthMfaVerifySetup,
} from '@/generated-rq/mfa/mfa-management';
import { useVyzorTranslation } from '@/hooks/i18n';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { formatDateTime } from './profile-page';

type Step = 'idle' | 'setup' | 'codes' | 'regenerate' | 'disable';

interface PendingEnrollment {
  id: string;
  secret: string;
  uri: string;
}

function messageOf(error: unknown): string {
  return (error as { message?: string })?.message ?? '';
}

/**
 * Self-service two-factor authentication.
 *
 * MFA is optional for a general account: the switch is off until the person
 * turns it on, and only an organisation policy (or instance-admin authority)
 * makes it required. When it is required the "turn off" action is withheld.
 */
export function TwoFactorSection() {
  const styles = useStyles2(getStyles);
  const { t } = useVyzorTranslation();

  // Cheap read, but it is mounted with the Security tab: do not refetch on every
  // window focus. The auth endpoints share a small budget and the state only
  // changes through this section's own mutations, which refetch explicitly.
  const status = useGetAuthMfaStatus({ query: { staleTime: 60_000, refetchOnWindowFocus: false } });
  const enroll = usePostAuthMfaEnroll();
  const verifySetup = usePostAuthMfaVerifySetup();
  const disable = usePostAuthMfaDisable();
  const regenerate = usePostAuthMfaRegenerateBackupCodes();

  const [step, setStep] = useState<Step>('idle');
  const [enrollment, setEnrollment] = useState<PendingEnrollment | null>(null);
  const [codes, setCodes] = useState<string[] | null>(null);
  const [code, setCode] = useState('');
  const [useBackupCode, setUseBackupCode] = useState(false);

  const data = status.data;
  const enabled = Boolean(data?.mfa_enabled);
  const required = Boolean(data?.required_by_org || data?.required_for_instance_admin);

  const reset = () => {
    setStep('idle');
    setCode('');
    setUseBackupCode(false);
    setEnrollment(null);
    setCodes(null);
  };

  const startSetup = () => {
    enroll.mutate(undefined, {
      onSuccess: (result) => {
        if (!result?.enrollment_id || !result?.secret) {
          notifyError(t('security.mfa.setupFailed', { defaultValue: 'Could not start two-factor setup' }));
          return;
        }
        setEnrollment({ id: result.enrollment_id, secret: result.secret, uri: result.uri ?? '' });
        setCode('');
        setStep('setup');
      },
      onError: (error) =>
        notifyError(
          t('security.mfa.setupFailed', { defaultValue: 'Could not start two-factor setup' }),
          messageOf(error),
        ),
    });
  };

  const confirmSetup = () => {
    if (!enrollment) return;
    verifySetup.mutate(
      { data: { enrollment_id: enrollment.id, code } },
      {
        onSuccess: (result) => {
          setCodes(result.backup_codes ?? []);
          setStep('codes');
          void status.refetch();
        },
        onError: (error) =>
          notifyError(t('security.mfa.invalidCode', { defaultValue: 'That code did not match' }), messageOf(error)),
      },
    );
  };

  const confirmDisable = () => {
    disable.mutate(
      { data: useBackupCode ? { backup_code: code } : { code } },
      {
        onSuccess: () => {
          notifySuccess(
            t('security.mfa.disabledTitle', { defaultValue: 'Two-factor authentication turned off' }),
            t('security.mfa.disabledBody', {
              defaultValue: 'You will be asked for your password only on your next sign-in.',
            }),
          );
          reset();
          void status.refetch();
        },
        onError: (error) =>
          notifyError(t('security.mfa.invalidCode', { defaultValue: 'That code did not match' }), messageOf(error)),
      },
    );
  };

  const confirmRegenerate = () => {
    regenerate.mutate(
      { data: { code } },
      {
        onSuccess: (result) => {
          setCodes(result.backup_codes ?? []);
          setStep('codes');
          void status.refetch();
        },
        onError: (error) =>
          notifyError(t('security.mfa.invalidCode', { defaultValue: 'That code did not match' }), messageOf(error)),
      },
    );
  };

  return (
    <section className={styles.group}>
      <h3 className={styles.groupTitle}>
        {t('security.mfa.title', { defaultValue: 'Two-factor authentication' })}
      </h3>
      <div className={styles.groupBody}>
        {status.isLoading ? (
          <LoadingPlaceholder text={t('security.mfa.loading', { defaultValue: 'Reading your MFA state…' })} />
        ) : null}

        {status.isError ? (
          <Alert severity="error" title={t('security.mfa.loadFailed', { defaultValue: 'Could not read your MFA state' })}>
            {messageOf(status.error)}
          </Alert>
        ) : null}

        {data && step === 'idle' ? (
          <>
            <div className={styles.row}>
              <div className={styles.rowText}>
                <span className={styles.rowLabel}>
                  {enabled
                    ? t('security.mfa.on', { defaultValue: 'On' })
                    : t('security.mfa.off', { defaultValue: 'Off' })}
                  <span className={required ? styles.badgeRequired : styles.badgeOptional}>
                    {required
                      ? t('security.mfa.required', { defaultValue: 'Required' })
                      : t('security.mfa.optional', { defaultValue: 'Optional' })}
                  </span>
                </span>
                <span className={styles.rowDescription}>
                  {enabled
                    ? t('security.mfa.onDesc', {
                        defaultValue:
                          'A 6-digit code from your authenticator app is asked for at every sign-in.',
                      })
                    : t('security.mfa.offDesc', {
                        defaultValue:
                          'Add a second step at sign-in. Off by default — turn it on whenever you want it.',
                      })}
                </span>
                {enabled && data.enrolled_at ? (
                  <span className={styles.rowDescription}>
                    {t('security.mfa.enrolledAt', {
                      defaultValue: 'Enabled {{when}}',
                      when: formatDateTime(data.enrolled_at),
                    })}
                  </span>
                ) : null}
                {enabled ? (
                  <span className={styles.rowDescription}>
                    {t('security.mfa.codesLeft', {
                      defaultValue: '{{count}} backup codes left',
                      count: data.backup_codes_remaining ?? 0,
                    })}
                  </span>
                ) : null}
              </div>
              <div className={styles.actions}>
                {enabled ? (
                  <>
                    <Button variant="secondary" size="sm" onClick={() => { setCode(''); setStep('regenerate'); }}>
                      {t('security.mfa.regenerate', { defaultValue: 'New backup codes' })}
                    </Button>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => { setCode(''); setUseBackupCode(false); setStep('disable'); }}
                      disabled={required}
                      title={
                        required
                          ? t('security.mfa.requiredCannotDisable', {
                              defaultValue: 'Your organisation requires two-factor authentication.',
                            })
                          : undefined
                      }
                    >
                      {t('security.mfa.turnOff', { defaultValue: 'Turn off' })}
                    </Button>
                  </>
                ) : (
                  <Button variant="primary" size="sm" onClick={startSetup} loading={enroll.isPending}>
                    {t('security.mfa.setUp', { defaultValue: 'Set up' })}
                  </Button>
                )}
              </div>
            </div>

            {required ? (
              <InfoBox title={t('security.mfa.requiredTitle', { defaultValue: 'Required for your account' })}>
                {data?.required_for_instance_admin
                  ? t('security.mfa.requiredAdmin', {
                      defaultValue:
                        'Instance administrators must use two-factor authentication. Set it up to keep deployment access.',
                    })
                  : t('security.mfa.requiredOrg', {
                      defaultValue:
                        'This organisation requires two-factor authentication before it opens a session.',
                    })}
              </InfoBox>
            ) : null}
          </>
        ) : null}

        {step === 'setup' && enrollment ? (
          <div className={styles.stack}>
            <Text weight="medium">
              {t('security.mfa.scan', { defaultValue: 'Add this account to your authenticator app' })}
            </Text>
            <p className={styles.hint}>
              {t('security.mfa.manualKey', {
                defaultValue: 'Enter this key manually if you cannot scan a QR code:',
              })}
            </p>
            <code className={styles.secret}>{enrollment.secret}</code>
            <p className={styles.hint}>{enrollment.uri}</p>
            <Field label={t('security.mfa.code', { defaultValue: '6-digit code' })}>
              <Input
                inputMode="numeric"
                autoComplete="one-time-code"
                maxLength={6}
                value={code}
                onChange={(event) => setCode(event.target.value.replace(/\D/g, ''))}
              />
            </Field>
            <div className={styles.actions}>
              <Button variant="secondary" size="sm" onClick={reset}>
                {t('cancel', { defaultValue: 'Cancel' })}
              </Button>
              <Button
                variant="primary"
                size="sm"
                onClick={confirmSetup}
                loading={verifySetup.isPending}
                disabled={code.length !== 6}
              >
                {t('security.mfa.verify', { defaultValue: 'Verify and turn on' })}
              </Button>
            </div>
          </div>
        ) : null}

        {step === 'codes' && codes ? (
          <div className={styles.stack}>
            <Text weight="medium">
              {t('security.mfa.codesTitle', { defaultValue: 'Save these backup codes now' })}
            </Text>
            <p className={styles.hint}>
              {t('security.mfa.codesHint', {
                defaultValue:
                  'Each code works once, if you lose your authenticator. They are shown only this once.',
              })}
            </p>
            <ul className={styles.codes}>
              {codes.map((entry) => (
                <li key={entry}>
                  <code>{entry}</code>
                </li>
              ))}
            </ul>
            <div className={styles.actions}>
              <Button variant="primary" size="sm" onClick={reset}>
                {t('security.mfa.saved', { defaultValue: "I've saved them" })}
              </Button>
            </div>
          </div>
        ) : null}

        {step === 'disable' ? (
          <div className={styles.stack}>
            <Text weight="medium">
              {t('security.mfa.disableTitle', { defaultValue: 'Turn off two-factor authentication' })}
            </Text>
            <Field
              label={
                useBackupCode
                  ? t('security.mfa.backupCode', { defaultValue: 'Backup code' })
                  : t('security.mfa.code', { defaultValue: '6-digit code' })
              }
            >
              <Input
                inputMode={useBackupCode ? 'text' : 'numeric'}
                autoComplete="one-time-code"
                value={code}
                onChange={(event) =>
                  setCode(useBackupCode ? event.target.value : event.target.value.replace(/\D/g, ''))
                }
              />
            </Field>
            <button type="button" className={styles.linkButton} onClick={() => { setUseBackupCode((v) => !v); setCode(''); }}>
              {useBackupCode
                ? t('security.mfa.useTotp', { defaultValue: 'Use an authenticator code instead' })
                : t('security.mfa.useBackup', { defaultValue: 'Use a backup code instead' })}
            </button>
            <div className={styles.actions}>
              <Button variant="secondary" size="sm" onClick={reset}>
                {t('cancel', { defaultValue: 'Cancel' })}
              </Button>
              <Button
                variant="primary"
                size="sm"
                onClick={confirmDisable}
                loading={disable.isPending}
                disabled={code.length === 0}
                aria-label={t('security.mfa.confirmOffAria', { defaultValue: 'Confirm turning off two-factor' })}
              >
                {t('security.mfa.confirmOff', { defaultValue: 'Turn off' })}
              </Button>
            </div>
          </div>
        ) : null}

        {step === 'regenerate' ? (
          <div className={styles.stack}>
            <Text weight="medium">
              {t('security.mfa.regenerateTitle', { defaultValue: 'Replace your backup codes' })}
            </Text>
            <Field label={t('security.mfa.code', { defaultValue: '6-digit code' })}>
              <Input
                inputMode="numeric"
                autoComplete="one-time-code"
                maxLength={6}
                value={code}
                onChange={(event) => setCode(event.target.value.replace(/\D/g, ''))}
              />
            </Field>
            <div className={styles.actions}>
              <Button variant="secondary" size="sm" onClick={reset}>
                {t('cancel', { defaultValue: 'Cancel' })}
              </Button>
              <Button
                variant="primary"
                size="sm"
                onClick={confirmRegenerate}
                loading={regenerate.isPending}
                disabled={code.length !== 6}
                aria-label={t('security.mfa.confirmRegenerateAria', { defaultValue: 'Confirm new backup codes' })}
              >
                {t('security.mfa.regenerate', { defaultValue: 'New backup codes' })}
              </Button>
            </div>
          </div>
        ) : null}
      </div>
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  group: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
  }),
  groupTitle: css({
    margin: 0,
    fontSize: theme.typography.size.md,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  groupBody: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    padding: theme.spacing(2),
    borderRadius: theme.shape.radius.md,
    border: `1px solid ${theme.colors.border.weak}`,
    backgroundColor: theme.colors.background.secondary,
  }),
  row: css({
    display: 'flex',
    alignItems: 'flex-start',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
  }),
  rowText: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
  }),
  rowLabel: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    color: theme.colors.text.primary,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  rowDescription: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.size.sm,
  }),
  badgeOptional: css({
    padding: '1px 6px',
    borderRadius: theme.shape.radius.sm,
    border: `1px solid ${theme.colors.border.weak}`,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.size.xs,
    fontWeight: theme.typography.fontWeightRegular,
  }),
  badgeRequired: css({
    padding: '1px 6px',
    borderRadius: theme.shape.radius.sm,
    border: `1px solid ${theme.colors.warning.text}`,
    color: theme.colors.warning.text,
    fontSize: theme.typography.size.xs,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  actions: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    flexShrink: 0,
  }),
  stack: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
  }),
  hint: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.size.sm,
  }),
  secret: css({
    display: 'inline-block',
    padding: theme.spacing(0.75),
    borderRadius: theme.shape.radius.sm,
    border: `1px solid ${theme.colors.border.weak}`,
    backgroundColor: theme.colors.background.primary,
    fontFamily: theme.typography.fontFamilyMonospace,
    letterSpacing: '0.08em',
    color: theme.colors.text.primary,
    wordBreak: 'break-all',
  }),
  codes: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    gap: theme.spacing(0.5),
    margin: 0,
    padding: 0,
    listStyle: 'none',
    '& code': {
      fontFamily: theme.typography.fontFamilyMonospace,
      color: theme.colors.text.primary,
    },
  }),
  linkButton: css({
    alignSelf: 'flex-start',
    padding: 0,
    border: 'none',
    background: 'none',
    color: theme.colors.text.link,
    cursor: 'pointer',
    fontSize: theme.typography.size.sm,
  }),
});
