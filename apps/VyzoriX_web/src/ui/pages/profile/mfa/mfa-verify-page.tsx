import { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Alert, Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { usePostAuthMfaVerifySetup } from '@/generated-rq/mfa/mfa-management';
import { useMfaSetupStore } from '@/stores';
import { MfaFlowPage } from './mfa-flow-page';
import { OtpInput } from './otp-input';

export function MfaVerifyPage() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const enrollment = useMfaSetupStore((s) => s.enrollment);
  const setCodes = useMfaSetupStore((s) => s.setCodes);
  const verify = usePostAuthMfaVerifySetup();
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!enrollment) {
      void navigate({ to: '/profile/security/mfa/setup' as never, replace: true });
    }
  }, [enrollment, navigate]);

  const submit = (value = code) => {
    if (!enrollment || value.length !== 6) return;
    setError(null);
    verify.mutate(
      { data: { enrollment_id: enrollment.id, code: value } },
      {
        onSuccess: (result) => {
          setCodes(result.backup_codes ?? []);
          void navigate({ to: '/profile/security/mfa/backup-codes' as never });
        },
        onError: (err) => {
          setError((err as { message?: string })?.message ?? 'That code did not match. Try the next one.');
          setCode('');
        },
      },
    );
  };

  return (
    <MfaFlowPage
      title="Verify your authenticator"
      subtitle="Enter the 6-digit code your app shows"
      step={2}
      totalSteps={3}
    >
      <p className={styles.hint}>
        Open your authenticator app and enter the current 6-digit code for this account.
      </p>
      {error ? (
        <Alert severity="error" title="Verification failed">
          {error}
        </Alert>
      ) : null}
      <OtpInput
        value={code}
        onChange={setCode}
        onComplete={submit}
        autoFocus
        disabled={verify.isPending}
        ariaLabel="Verification code"
      />
      <div className={styles.actions}>
        <Button
          variant="secondary"
          onClick={() => void navigate({ to: '/profile/security/mfa/setup' as never })}
        >
          Back
        </Button>
        <Button
          variant="primary"
          onClick={() => submit()}
          loading={verify.isPending}
          disabled={code.length !== 6}
        >
          Verify and turn on
        </Button>
      </div>
    </MfaFlowPage>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  hint: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
});
