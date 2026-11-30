import { createFileRoute } from '@tanstack/react-router';
import {
  PermissionsPage,
  isPermissionsTab,
  type PermissionsTab,
} from '@/ui/pages/permissions/permissions-page';

interface PermissionsSearch {
  tab?: string;
}

function PermissionsRoute() {
  const { tab } = Route.useSearch();
  const active: PermissionsTab = isPermissionsTab(tab) ? tab : 'members';
  return <PermissionsPage tab={active} />;
}

export const Route = createFileRoute('/permissions/')({
  validateSearch: (search: Record<string, unknown>): PermissionsSearch => ({
    tab: typeof search.tab === 'string' ? search.tab : undefined,
  }),
  component: PermissionsRoute,
});
