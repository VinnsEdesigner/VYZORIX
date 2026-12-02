import { useEffect, useRef, useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import {
  Alert,
  Button,
  InfoBox,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useGetAuthMfaStatus, usePostAuthMfaEnroll } from '@/generated-rq/mfa/mfa-management';
import { useMfaSetupStore } from '@/stores';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { MfaFlowPage } from './mfa-flow-page';
import { MfaQr } from './mfa-qr';

const APP_SUGGESTIONS = ['1Password', 'Authy', 'Google Authenticator', 'Microsoft Authenticator'];

export function MfaSetupPage() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const status = useGetAuthMfaStatus({ query: { staleTime: 60_000 } });
  const enroll = usePostAuthMfaEnroll();
  const enrollment = useMfaSetupStore((s) => s.enrollment);
  const setEnrollment = useMfaSetupStore((s) => s.setEnrollment);
  const clear = useMfaSetupStore((s) => s.clear);
  const [showKey, setShowKey] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [now, setNow] = useState(Date.now());
  const started = useRef(false);

  const start = () => {
    setError(null);
    enroll.mutate(undefined, {
      onSuccess: (result) => {
        if (!result?.enrollment_id || !result?.secret) {
          setError('Could not start two-factor setup. Try again.');
          return;
        }
        setEnrollment({
          id: result.enrollment_id,
          secret: result.secret,
          uri: result.uri ?? '',
          expiresAt: result.expires_at ?? Date.now() + 10 * 60_000,
        });
      },
      onError: (err) => setError((err as { message?: string })?.message ?? 'Could not start two-factor setup.'),
    });
  };

  useEffect(() => {
    if (started.current) return;
    if (enrollment && enrollment.expiresAt > Date.now()) return;
    started.current = true;
    start();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);

  const remaining = enrollment ? Math.max(0, enrollment.expiresAt - now) : 0;
  const expired = Boolean(enrollment) && remaining <= 0;
  const minutes = Math.floor(remaining / 60_000);
  const seconds = Math.floor((remaining % 60_000) / 1000);

  const copy = async (value: string) => {
    try {
      await navigator.clipboard.writeText(value);
      notifySuccess('Copied');
    } catch {
      notifyError('Could not copy');
    }
  };

  if (status.data?.mfa_enabled) {
    return (
      <MfaFlowPage title="Two-factor authentication" subtitle="Already enabled" step={1} totalSteps={3}>
        <InfoBox title="Already on">Two-factor authentication is already enabled for this account.</InfoBox>
        <Button variant="primary" onClick={() => void navigate({ to: '/profile', search: { tab: 'security' } as never })}>
          Back to security
        </Button>
      </MfaFlowPage>
    );
  }

  return (
    <MfaFlowPage
      title="Set up two-factor authentication"
      subtitle="Scan a code with your authenticator app, then verify it"
      step={1}
      totalSteps={3}
    >
      {error ? (
        <Alert severity="error" title="Could not start setup">
          {error}
        </Alert>
      ) : null}

      {!enrollment && enroll.isPending ? <LoadingPlaceholder text="Preparing your setup code…" /> : null}

      {enrollment ? (
        <>
          <div className={styles.intro}>
            <div>
              <h3 className={styles.heading}>1. Open your authenticator app</h3>
              <p className={styles.hint}>
                Use any TOTP app: {APP_SUGGESTIONS.join(', ')}.
              </p>
            </div>
            <div>
              <h3 className={styles.heading}>2. Scan this code</h3>
              <MfaQr uri={enrollment.uri} />
            </div>
          </div>

          <div className={styles.keyBlock}>
            <button type="button" className={styles.linkButton} onClick={() => setShowKey((value) => !value)}>
              {showKey ? "Can't scan? Hide setup key" : "Can't scan? Show setup key"}
            </button>
            {showKey ? (
              <div className={styles.keyRow}>
                <code className={styles.secret}>{enrollment.secret}</code>
                <Button variant="secondary" size="sm" onClick={() => void copy(enrollment.secret)}>
                  Copy
                </Button>
              </div>
            ) : null}
          </div>

          <p className={expired ? styles.expired : styles.hint}>
            {expired
              ? 'This setup code expired. Start over to get a new one.'
              : `This setup code expires in ${minutes}:${String(seconds).padStart(2, '0')}.`}
          </p>

          <div className={styles.actions}>
            <Button
              variant="secondary"
              onClick={() => {
                clear();
                void navigate({ to: '/profile', search: { tab: 'security' } as never });
              }}
            >
              Cancel
            </Button>
            {expired ? (
              <Button variant="primary" onClick={start} loading={enroll.isPending}>
                Start over
              </Button>
            ) : (
              <Button
                variant="primary"
                onClick={() => void navigate({ to: '/profile/security/mfa/verify' as never })}
              >
                Next
              </Button>
            )}
          </div>
        </>
      ) : null}
    </MfaFlowPage>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  intro: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  heading: css({ margin: 0, fontSize: theme.typography.h6.fontSize, fontWeight: theme.typography.fontWeightMedium }),
  hint: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  expired: css({ margin: 0, color: theme.colors.error.text, fontSize: theme.typography.sm.fontSize }),
  keyBlock: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  keyRow: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  secret: css({
    padding: theme.spacing(1),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.secondary,
    fontFamily: theme.typography.fontFamilyMonospace,
    letterSpacing: '0.08em',
    wordBreak: 'break-all',
  }),
  linkButton: css({
    alignSelf: 'flex-start',
    padding: 0,
    border: 'none',
    background: 'none',
    color: theme.colors.text.link,
    cursor: 'pointer',
    fontSize: theme.typography.sm.fontSize,
  }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
});
