import { useEffect } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { Button } from '@vyzorix/ui';
import { useMfaSetupStore } from '@/stores';
import { BackupCodesPanel } from './backup-codes-panel';
import { MfaFlowPage } from './mfa-flow-page';

export function MfaBackupCodesPage() {
  const navigate = useNavigate();
  const codes = useMfaSetupStore((s) => s.codes);
  const mode = useMfaSetupStore((s) => s.mode);
  const clear = useMfaSetupStore((s) => s.clear);

  useEffect(() => {
    if (!codes) {
      void navigate({
        to: mode === 'regenerate' ? ('/profile/security/mfa/regenerate' as never) : ('/profile/security/mfa/setup' as never),
        replace: true,
      });
    }
  }, [codes, mode, navigate]);

  const done = () => {
    clear();
    void navigate({ to: '/profile', search: { tab: 'security' } as never });
  };

  return (
    <MfaFlowPage
      title={mode === 'regenerate' ? 'New backup codes' : 'Save your backup codes'}
      subtitle="Store these somewhere safe before you continue"
      step={3}
      totalSteps={3}
    >
      {codes ? (
        <BackupCodesPanel codes={codes} onDone={done} />
      ) : (
        <Button variant="secondary" onClick={done}>
          Back to security
        </Button>
      )}
    </MfaFlowPage>
  );
}
