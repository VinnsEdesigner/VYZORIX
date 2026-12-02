import { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Alert, Button, LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useGetAuthMfaStatus, usePostAuthMfaRegenerateBackupCodes } from '@/generated-rq/mfa/mfa-management';
import { useMfaSetupStore } from '@/stores';
import { MfaFlowPage } from './mfa-flow-page';
import { OtpInput } from './otp-input';

export function MfaRegeneratePage() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const status = useGetAuthMfaStatus({ query: { staleTime: 0 } });
  const regenerate = usePostAuthMfaRegenerateBackupCodes();
  const setCodes = useMfaSetupStore((s) => s.setCodes);
  const setMode = useMfaSetupStore((s) => s.setMode);
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!status.isLoading && status.data && !status.data.mfa_enabled) {
      void navigate({ to: '/profile', search: { tab: 'security' } as never, replace: true });
    }
  }, [status.isLoading, status.data, navigate]);

  const submit = (value = code) => {
    if (value.length !== 6) return;
    setError(null);
    regenerate.mutate(
      { data: { code: value } },
      {
        onSuccess: (result) => {
          setCodes(result.backup_codes ?? []);
          setMode('regenerate');
          void navigate({ to: '/profile/security/mfa/backup-codes' as never });
        },
        onError: (err) => {
          setError((err as { message?: string })?.message ?? 'That code did not match. Try again.');
          setCode('');
        },
      },
    );
  };

  return (
    <MfaFlowPage
      title="Replace backup codes"
      subtitle="Prove it is you before the old codes are invalidated"
      step={2}
      totalSteps={3}
    >
      {status.isLoading ? <LoadingPlaceholder text="Checking your MFA state…" /> : null}
      <p className={styles.hint}>
        Enter a current 6-digit code from your authenticator app. The old backup codes stop working as
        soon as the new set is created.
      </p>
      {error ? (
        <Alert severity="error" title="Could not replace backup codes">
          {error}
        </Alert>
      ) : null}
      <OtpInput
        value={code}
        onChange={setCode}
        onComplete={submit}
        autoFocus
        disabled={regenerate.isPending}
        ariaLabel="Backup code verification"
      />
      <div className={styles.actions}>
        <Button
          variant="secondary"
          onClick={() => void navigate({ to: '/profile', search: { tab: 'security' } as never })}
        >
          Cancel
        </Button>
        <Button
          variant="primary"
          onClick={() => submit()}
          loading={regenerate.isPending}
          disabled={code.length !== 6}
        >
          Replace codes
        </Button>
      </div>
    </MfaFlowPage>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  hint: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
});
