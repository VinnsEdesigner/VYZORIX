import { LoadingPlaceholder } from '@vyzorix/ui';
import { useRouterState } from '@tanstack/react-router';
import { useCurrentOrganizationId } from '@/hooks/_shared';
import { useOrganizations } from '@/hooks/organization';
import { useGetAuthMfaStatus } from '@/generated-rq/mfa/mfa-management';
import { MfaRequiredSurface } from '@/ui/components/shared/mfa-required-surface';
import { useVyzorTranslation } from '@/hooks/i18n';
import { CreateOrganizationPage } from '@/ui/pages/organizations/create-organization-page';

export function OrganisationGate({ children }: { children: React.ReactNode }) {
  const { t } = useVyzorTranslation();
  const { data, isLoading, isError } = useOrganizations();
  const organizationId = useCurrentOrganizationId();
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const mfa = useGetAuthMfaStatus({
    query: { enabled: Boolean(organizationId), staleTime: 30_000 },
  });

  // Account-level surfaces stay reachable so a blocked member can enrol. Everything
  // organisation-scoped waits behind the policy.
  const accountSurface =
    pathname.startsWith('/profile') ||
    pathname.startsWith('/notifications') ||
    pathname.startsWith('/api-keys') ||
    pathname.startsWith('/organizations');

  if (isLoading) {
    return (
      <LoadingPlaceholder
        text={t('organizations.loading', { defaultValue: 'Loading organisations…' })}
      />
    );
  }

  if (!isError && (data?.organizations ?? []).length === 0) {
    return <CreateOrganizationPage />;
  }

  if (organizationId && mfa.isLoading && !mfa.data) {
    return (
      <LoadingPlaceholder
        text={t('organizations.mfa.checking', { defaultValue: 'Checking two-factor policy…' })}
      />
    );
  }

  if (
    organizationId &&
    !accountSurface &&
    mfa.data?.required_by_org &&
    !mfa.data.mfa_enabled
  ) {
    return <MfaRequiredSurface />;
  }

  return <>{children}</>;
}
