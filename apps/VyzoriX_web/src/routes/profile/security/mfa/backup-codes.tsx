import { createFileRoute } from '@tanstack/react-router';
import { MfaBackupCodesPage } from '@/ui/pages/profile/mfa/mfa-backup-codes-page';

export const Route = createFileRoute('/profile/security/mfa/backup-codes')({
  component: MfaBackupCodesPage,
});
