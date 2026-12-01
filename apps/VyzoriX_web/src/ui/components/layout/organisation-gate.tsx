import { LoadingPlaceholder } from '@vyzorix/ui';
import { useOrganizations } from '@/hooks/organization';
import { useVyzorTranslation } from '@/hooks/i18n';
import { CreateOrganizationPage } from '@/ui/pages/organizations/create-organization-page';

/**
 * A signed-in account with no organisation has nowhere to go: every console
 * surface is tenant-scoped, and the organisation picker has nothing to pick.
 * Rather than showing an empty shell, put the existing creation page in front
 * of them until the first organisation exists.
 *
 * The list is the source of truth (not the `needs_organization` flag), so the
 * page also disappears the moment the query sees the new organisation.
 */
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

  // A failed list is not "no organisations": let the routed page surface the
  // error rather than trapping the person on a create form.
  if (!isError && (data?.organizations ?? []).length === 0) {
    return <CreateOrganizationPage />;
  }

  return <>{children}</>;
}
