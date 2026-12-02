import { createFileRoute } from '@tanstack/react-router';
import { MfaSetupPage } from '@/ui/pages/profile/mfa/mfa-setup-page';

export const Route = createFileRoute('/profile/security/mfa/setup')({
  component: MfaSetupPage,
});
