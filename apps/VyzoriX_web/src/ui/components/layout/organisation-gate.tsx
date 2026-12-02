import { LoadingPlaceholder } from '@vyzorix/ui';
import { useOrganizations } from '@/hooks/organization';
import { useVyzorTranslation } from '@/hooks/i18n';
import { CreateOrganizationPage } from '@/ui/pages/organizations/create-organization-page';

export function OrganisationGate({ children }: { children: React.ReactNode }) {
  const { t } = useVyzorTranslation();
  const { data, isLoading, isError } = useOrganizations();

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

  return <>{children}</>;
}
