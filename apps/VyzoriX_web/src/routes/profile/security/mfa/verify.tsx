import { createFileRoute } from '@tanstack/react-router';
import { MfaVerifyPage } from '@/ui/pages/profile/mfa/mfa-verify-page';

export const Route = createFileRoute('/profile/security/mfa/verify')({
  component: MfaVerifyPage,
});
