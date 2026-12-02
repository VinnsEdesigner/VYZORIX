import { useNavigate } from '@tanstack/react-router';
import { Button } from '@vyzorix/ui';
import { useAuthStore } from '@/stores';
import { StatusSurface } from '@/ui/components/shared/surface-state';

export function MfaRequiredSurface() {
  const navigate = useNavigate();
  const organizationId = useAuthStore((s) => s.organizationId);
  const organizationName = useAuthStore(
    (s) => s.user?.organizations?.find((org) => org.id === organizationId)?.name,
  );

  const subject = organizationName ? `${organizationName} requires` : 'This organisation requires';

  return (
    <StatusSurface
      icon="shield"
      tone="warning"
      title="Two-factor authentication required"
      detail={
        <div>
          <p style={{ margin: 0 }}>
            {subject} two-factor authentication before it opens. Your account is signed in, but the
            organisation is closed until you enrol.
          </p>
          <p style={{ margin: '8px 0 0' }}>
            Set up an authenticator app, verify one code, then return. Nothing else in the organisation
            has changed.
          </p>
        </div>
      }
      actions={
        <>
          <Button
            variant="primary"
            size="sm"
            onClick={() => void navigate({ to: '/profile/security/mfa/setup' as never })}
          >
            Set up two-factor authentication
          </Button>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => void navigate({ to: '/profile', search: { tab: 'security' } as never })}
          >
            Account security
          </Button>
        </>
      }
    />
  );
}
