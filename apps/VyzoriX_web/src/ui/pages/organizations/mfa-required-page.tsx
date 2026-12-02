import { Page } from '@/ui/components/layout';
import { MfaRequiredSurface } from '@/ui/components/shared/mfa-required-surface';

export function MfaRequiredPage() {
  return (
    <Page
      title="Two-factor authentication required"
      subTitle="This organisation is closed until your account enrols"
    >
      <MfaRequiredSurface />
    </Page>
  );
}
