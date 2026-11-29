import { createFileRoute } from '@tanstack/react-router';
import { OrganizationSettingsPage } from '@/ui/pages/organization-settings/organization-settings-page';
import { isSettingsTab, type SettingsTab } from '@/ui/pages/organization-settings/settings-tabs';

interface SettingsSearch {
  tab?: SettingsTab;
}

function SettingsRoute() {
  const { tab } = Route.useSearch();
  const navigate = Route.useNavigate();

  return (
    <OrganizationSettingsPage
      tab={tab ?? 'preferences'}
      onTabChange={(next) =>

        void navigate({ search: (prev) => ({ ...prev, tab: next }), replace: true })
      }
    />
  );
}

export const Route = createFileRoute('/settings/')({
  validateSearch: (search: Record<string, unknown>): SettingsSearch => ({
    tab: isSettingsTab(search.tab) ? search.tab : undefined,
  }),
  component: SettingsRoute,
});
