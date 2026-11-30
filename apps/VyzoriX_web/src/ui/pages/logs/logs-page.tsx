import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { Button, Combobox, Icon, LoadingPlaceholder, Tabs, useStyles2, type VyzorixTheme, type TabItem } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { EmptySurface, StatusSurface } from '@/ui/components/shared/surface-state';
import { describeError } from '@/lib/error';
import { useCurrentOrganizationId } from '@/hooks/_shared';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import {
  actionLabel,
  useActivityFacets,
  useActivityLog,
  useActivityVolume,
  type LogScope,
  type VolumeDimension,
} from '@/hooks/logs';
import { ActivityRow } from './activity-row';
import { LogsVolumeView } from './logs-volume-view';

export type LogsTab = 'entries' | 'volume';

const SCOPE_TABS: TabItem<LogScope>[] = [
  { label: 'Mine', value: 'personal' as const, icon: 'user' as const },
  { label: 'Organisation', value: 'organization' as const, icon: 'users' as const },
  { label: 'Instance', value: 'instance' as const, icon: 'server' as const },
];

const RESULT_OPTIONS = [
  { value: '', label: 'Any result' },
  { value: 'success', label: 'Success' },
  { value: 'failure', label: 'Failure' },
  { value: 'blocked', label: 'Blocked' },
];

export function LogsPage({ tab = 'entries' }: { tab?: LogsTab }) {
  const styles = useStyles2(getStyles);
  const organizationId = useCurrentOrganizationId();
  const capabilities = useCapabilities();
  const [scope, setScope] = useState<LogScope>('personal');
  const [action, setAction] = useState('');
  const [result, setResult] = useState('');
  const [search, setSearch] = useState('');
  const [by, setBy] = useState<VolumeDimension>('result');

  const [bucketStart, setBucketStart] = useState<number | null>(null);

  const canOrgLog = capabilities.can('audit.read');
  const canInstanceLog = capabilities.can('audit.read.instance', 'instance:*');

  const tabs: TabItem<LogScope>[] = useMemo(
    () =>
      SCOPE_TABS.flatMap((scopeTab) => {
        if (scopeTab.value === 'organization') {
          return [{ ...scopeTab, disabled: organizationId === null || !canOrgLog }];
        }
        if (scopeTab.value === 'instance') {
          return canInstanceLog ? [scopeTab] : [];
        }
        return [scopeTab];
      }),
    [organizationId, canOrgLog, canInstanceLog],
  );
  const availableScopes = tabs.filter((scopeTab) => !scopeTab.disabled).map((scopeTab) => scopeTab.value);
  const activeScope: LogScope = availableScopes.includes(scope) ? scope : 'personal';

  const filters = { action, result, search };
  const log = useActivityLog(activeScope, filters);
  const facetQuery = useActivityFacets(activeScope, filters);
  const volumeQuery = useActivityVolume(activeScope, filters, { by });

  const actionOptions = useMemo(
    () => [{ value: '', label: 'Any action' }, ...facetQuery.facets.actions.map((f) => ({ value: f.value, label: `${actionLabel(f.value)} (${f.count})` }))],
    [facetQuery.facets.actions],
  );

  const entries = log.entries;
  const bucketMs = volumeQuery.volume.bucketMs;
  const visible =
    bucketStart === null || bucketMs <= 0
      ? entries
      : entries.filter((entry) => {
          const at = entry.createdAt.getTime();

          return at >= bucketStart && at < bucketStart + bucketMs;
        });

  const clearFilters = () => {
    setBucketStart(null);
    setAction('');
    setResult('');
    setSearch('');
  };

  return (
    <Page
      title="Logs"
      subTitle="Activity across the console — what happened, who did it, and to what"
      actions={
        <Button variant="secondary" size="sm" icon="refresh-cw" onClick={() => void log.refetch()} loading={log.isFetching}>
          Refresh
        </Button>
      }
    >
      <div className={styles.tabsRow}>
        <Tabs tabs={tabs} value={activeScope} onChange={setScope} aria-label="Log scope" />
        {organizationId === null ? (
          <span className={styles.tabsHint}>Select an organisation to read its log.</span>
        ) : !canOrgLog ? (
          <span className={styles.tabsHint}>Your role cannot read the organisation log.</span>
        ) : null}
      </div>

      <div className={styles.toolbar}>
        <div className={styles.search}>
          <Icon name="search" size="sm" />
          <input
            className={styles.searchInput}
            type="search"
            placeholder="Search action, resource, actor or trace…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            aria-label="Search activity"
          />
        </div>
        <div className={styles.filter}>
          <Combobox options={actionOptions} value={action} onChange={(v) => setAction(v ?? '')} isClearable aria-label="Filter by action" placeholder="Any action" />
        </div>
        <div className={styles.filter}>
          <Combobox options={RESULT_OPTIONS} value={result} onChange={(v) => setResult(v ?? '')} aria-label="Filter by result" />
        </div>
      </div>

      {tab === 'volume' ? (
        <LogsVolumeView
          volume={volumeQuery.volume}
          isPending={volumeQuery.isPending}
          isError={volumeQuery.isError}
          error={volumeQuery.error}
          isFetching={volumeQuery.isFetching}
          by={by}
          onByChange={setBy}
          onRefetch={() => void volumeQuery.refetch()}
          onSelectBucket={(start) => setBucketStart((current) => (current === start ? null : start))}
        />
      ) : log.isPending ? (
        <LoadingPlaceholder text="Reading the activity log…" />
      ) : log.isError ? (
        <StatusSurface
          icon="alert-triangle"
          tone="error"
          title="Could not read the activity log"
          detail={describeError(log.error)}
          actions={<Button variant="secondary" size="sm" icon="refresh-cw" onClick={() => void log.refetch()}>Try again</Button>}
        />
      ) : visible.length === 0 ? (
        <EmptySurface
          illustration="activity"
          title={
            bucketStart !== null
              ? 'Nothing in that bucket'
              : hasFilters(action, result, search)
                ? 'No activity matches these filters'
                : 'No activity yet'
          }
          detail={
            bucketStart !== null
              ? 'That bucket has no entries in what is loaded. Clear the selection to see the full table.'
              : hasFilters(action, result, search)
                ? 'Nothing in this scope matches the filters. Clear them to see everything.'
                : activeScope === 'organization'
                  ? 'Nothing has been recorded in this organisation yet. Activity appears here as people act.'
                  : activeScope === 'instance'
                    ? 'No deployment-level admin activity has been recorded yet.'
                    : 'Nothing has been recorded on your account yet. Your actions will appear here.'
          }
          actions={
            bucketStart !== null || hasFilters(action, result, search) ? (
              <Button variant="secondary" size="sm" onClick={clearFilters}>
                Clear filters
              </Button>
            ) : undefined
          }
        />
      ) : (
        <>
          <div className={styles.table}>
            <div className={styles.head}>
              <span>When</span>
              <span>Action</span>
              <span>Actor</span>
              <span className={styles.resourceHead}>Resource</span>
              <span>Result</span>
              <span />
            </div>
            <div className={styles.stream}>
              {visible.map((entry) => (
                <ActivityRow key={entry.id} entry={entry} onFilterAction={(next) => setAction(next)} />
              ))}
            </div>
          </div>

          <div className={styles.footer}>
            <span className={styles.count}>
              {visible.length} {visible.length === 1 ? 'entry' : 'entries'}
              {bucketStart !== null ? ' in the selected bucket' : ''}
            </span>
            {log.hasNextPage ? (
              <Button variant="secondary" size="sm" onClick={() => void log.fetchNextPage()} loading={log.isFetchingNextPage}>
                Load more
              </Button>
            ) : (
              <span className={styles.count}>End of the log</span>
            )}
          </div>
        </>
      )}
    </Page>
  );
}

function hasFilters(action: string, result: string, search: string): boolean {
  return Boolean(action || result || search.trim());
}

const getStyles = (theme: VyzorixTheme) => ({
  tabsRow: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(2), flexWrap: 'wrap', marginBottom: theme.spacing(2) }),
  tabsHint: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.disabled }),
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1.5), flexWrap: 'wrap', marginBottom: theme.spacing(2) }),
  search: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    flex: '1 1 280px',
    maxWidth: 420,
    padding: `0 ${theme.spacing(1.5)}`,
    height: 32,
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    color: theme.colors.text.disabled,
    '&:focus-within': { borderColor: theme.colors.primary.border },
  }),
  searchInput: css({
    flex: 1,
    minWidth: 0,
    background: 'transparent',
    border: 'none',
    outline: 'none',
    font: 'inherit',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
    '&::placeholder': { color: theme.colors.text.disabled },
  }),
  filter: css({ minWidth: 180 }),
  table: css({
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    overflow: 'hidden',
    background: theme.colors.background.primary,
  }),
  head: css({
    display: 'grid',
    gridTemplateColumns: '96px minmax(140px, 1.4fr) minmax(120px, 1fr) minmax(140px, 1.2fr) 96px 24px',
    gap: theme.spacing(1.5),
    padding: `${theme.spacing(1)} ${theme.spacing(2)}`,
    background: theme.colors.background.secondary,
    borderBottom: `1px solid ${theme.colors.border.medium}`,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.secondary,
    textTransform: 'uppercase',
    letterSpacing: '0.04em',
    [theme.breakpoints.down('md')]: { gridTemplateColumns: '1fr auto', '& > :nth-child(n+3)': { display: 'none' } },
  }),
  resourceHead: css({ [theme.breakpoints.down('md')]: { display: 'none' } }),
  stream: css({ maxHeight: '58vh', overflowY: 'auto' }),
  footer: css({ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: theme.spacing(2), marginTop: theme.spacing(2) }),
  count: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.disabled }),
});
