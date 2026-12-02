import { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import {
  Alert,
  Button,
  Field,
  InfoBox,
  Input,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useGetAuthMfaStatus, usePostAuthMfaDisable } from '@/generated-rq/mfa/mfa-management';
import { notifySuccess } from '@/stores/toast-store';
import { MfaFlowPage } from './mfa-flow-page';
import { OtpInput } from './otp-input';

export function MfaDisablePage() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const status = useGetAuthMfaStatus({ query: { staleTime: 0 } });
  const disable = usePostAuthMfaDisable();
  const [code, setCode] = useState('');
  const [backupCode, setBackupCode] = useState('');
  const [useBackup, setUseBackup] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const required = Boolean(status.data?.required_by_org || status.data?.required_for_instance_admin);

  useEffect(() => {
    if (!status.isLoading && status.data && !status.data.mfa_enabled) {
      void navigate({ to: '/profile', search: { tab: 'security' } as never, replace: true });
    }
  }, [status.isLoading, status.data, navigate]);

  const submit = () => {
    const value = useBackup ? backupCode.trim() : code;
    if (!value) return;
    setError(null);
    disable.mutate(
      { data: useBackup ? { backup_code: value } : { code: value } },
      {
        onSuccess: () => {
          notifySuccess('Two-factor authentication turned off', 'You will be asked for your password at sign-in.');
          void navigate({ to: '/profile', search: { tab: 'security' } as never });
        },
        onError: (err) => {
          setError((err as { message?: string })?.message ?? 'That code did not match. Try again.');
          setCode('');
          setBackupCode('');
        },
      },
    );
  };

  return (
    <MfaFlowPage
      title="Turn off two-factor authentication"
      subtitle="This removes the second step from sign-in"
      step={2}
      totalSteps={3}
    >
      {status.isLoading ? <LoadingPlaceholder text="Checking your MFA state…" /> : null}
      {required ? (
        <InfoBox title="Required for your account">
          Your organisation or deployment requires two-factor authentication. You cannot turn it off.
        </InfoBox>
      ) : (
        <>
          <InfoBox title="What changes">
            You will only need your password at sign-in, and your other sessions will be signed out.
          </InfoBox>
          {error ? (
            <Alert severity="error" title="Could not turn off two-factor">
              {error}
            </Alert>
          ) : null}
          {useBackup ? (
            <Field label="Backup code">
              <Input
                value={backupCode}
                onChange={(event) => setBackupCode(event.target.value)}
                autoFocus
                autoComplete="one-time-code"
              />
            </Field>
          ) : (
            <OtpInput
              value={code}
              onChange={setCode}
              autoFocus
              disabled={disable.isPending}
              ariaLabel="Authenticator code"
            />
          )}
          <button type="button" className={styles.linkButton} onClick={() => setUseBackup((value) => !value)}>
            {useBackup ? 'Use an authenticator code instead' : 'Use a backup code instead'}
          </button>
        </>
      )}
      <div className={styles.actions}>
        <Button
          variant="secondary"
          onClick={() => void navigate({ to: '/profile', search: { tab: 'security' } as never })}
        >
          {required ? 'Back to security' : 'Cancel'}
        </Button>
        {!required ? (
          <Button
            variant="destructive"
            onClick={submit}
            loading={disable.isPending}
            disabled={useBackup ? backupCode.trim().length === 0 : code.length !== 6}
          >
            Turn off
          </Button>
        ) : null}
      </div>
    </MfaFlowPage>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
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
