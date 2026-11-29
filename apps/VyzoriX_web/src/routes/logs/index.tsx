import { createFileRoute } from '@tanstack/react-router';
import { LogsPage, type LogsTab } from '@/ui/pages/logs/logs-page';

const TABS: readonly LogsTab[] = ['entries', 'volume'];

function isLogsTab(value: string | undefined): value is LogsTab {
  return value !== undefined && (TABS as readonly string[]).includes(value);
}

function LogsRoute() {
  const { tab } = Route.useSearch();

  return <LogsPage tab={isLogsTab(tab) ? tab : 'entries'} />;
}

export const Route = createFileRoute('/logs/')({
  validateSearch: (search: Record<string, unknown>): { tab?: string } => ({
    tab: typeof search.tab === 'string' ? search.tab : undefined,
  }),
  component: LogsRoute,
});
