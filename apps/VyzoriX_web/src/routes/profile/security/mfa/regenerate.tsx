import { createFileRoute } from '@tanstack/react-router';
import { MfaRegeneratePage } from '@/ui/pages/profile/mfa/mfa-regenerate-page';

export const Route = createFileRoute('/profile/security/mfa/regenerate')({
  component: MfaRegeneratePage,
});
