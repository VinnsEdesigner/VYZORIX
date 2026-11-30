import { createFileRoute } from '@tanstack/react-router';
import { ApiKeysPage } from '@/ui/pages/developer/api-keys-page';

function ApiKeysRoute() {
  const { tab } = Route.useSearch();
  return <ApiKeysPage tab={tab === 'usage' ? 'usage' : 'keys'} />;
}

export const Route = createFileRoute('/api-keys/')({
  validateSearch: (search: Record<string, unknown>) => ({
    tab: search.tab === 'usage' ? 'usage' : 'keys',
  }),
  component: ApiKeysRoute,
});
