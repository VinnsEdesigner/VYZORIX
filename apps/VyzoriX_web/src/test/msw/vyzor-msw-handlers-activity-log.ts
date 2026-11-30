import { http, HttpResponse, delay } from 'msw';
import type { EntryJSON, FacetJSON, FacetsJSON, ListJSON, VolumeJSON } from '@vyzorix/api-client';

const now = Date.now();

export function buildActivityEntry(overrides: Partial<EntryJSON> = {}): EntryJSON {
  return {
    id: 'act-1',
    created_at: now - 60_000,
    action: 'login_success',
    result: 'success',
    actor: 'dev@vyzorix.local',
    actor_type: 'user',
    resource_type: '',
    resource_id: '',
    ip_address: '10.0.0.1',
    trace_id: 'trace-1',
    metadata: {},
    ...overrides,
  };
}

const PERSONAL_ENTRIES: EntryJSON[] = [
  buildActivityEntry({ id: 'act-1', action: 'login_success', result: 'success', created_at: now - 60_000 }),
  buildActivityEntry({ id: 'act-2', action: 'deploy_succeeded', result: 'success', resource_type: 'device', resource_id: 'dev-0001', created_at: now - 120_000, metadata: { version: '3' } }),
  buildActivityEntry({ id: 'act-3', action: 'deploy_failed', result: 'failure', resource_type: 'device', resource_id: 'dev-0002', created_at: now - 180_000 }),
];

const ORG_ENTRIES: EntryJSON[] = [
  ...PERSONAL_ENTRIES,
  buildActivityEntry({ id: 'act-4', action: 'member_invited', result: 'success', actor: 'admin@vyzorix.local', created_at: now - 240_000 }),
];

const INSTANCE_ENTRIES: EntryJSON[] = [
  buildActivityEntry({
    id: 'act-inst-1',
    action: 'admin_action',
    result: 'success',
    actor: 'root@vyzorix.local',
    message: 'Deleted user jane@acme.io',
    created_at: now - 300_000,
  }),
];

type ActivityScope = 'personal' | 'organization' | 'instance';

function scopeOf(url: URL): ActivityScope {
  const scope = url.searchParams.get('scope');

  return scope === 'organization' || scope === 'instance' ? scope : 'personal';
}

function entriesFor(scope: ActivityScope): EntryJSON[] {
  if (scope === 'organization') return ORG_ENTRIES;
  if (scope === 'instance') return INSTANCE_ENTRIES;

  return PERSONAL_ENTRIES;
}

const ACTIONS: FacetJSON[] = [
  { value: 'login_success', count: 1 },
  { value: 'deploy_succeeded', count: 1 },
  { value: 'deploy_failed', count: 1 },
];

const RESULTS: FacetJSON[] = [
  { value: 'success', count: 2 },
  { value: 'failure', count: 1 },
];

function filtered(entries: EntryJSON[], url: URL): EntryJSON[] {
  const action = url.searchParams.get('action');
  const result = url.searchParams.get('result');
  const search = url.searchParams.get('search')?.toLowerCase();

  return entries.filter((entry) => {
    if (action && entry.action !== action) return false;
    if (result && entry.result !== result) return false;
    if (search) {
      const haystack = `${entry.action} ${entry.actor} ${entry.resource_id} ${entry.trace_id}`.toLowerCase();
      if (!haystack.includes(search)) return false;
    }

    return true;
  });
}

export function createActivityLogHandlers() {
  return [
    http.get('/v1/logs', async ({ request }) => {
      await delay(20);
      const url = new URL(request.url);
      const scope = scopeOf(url);
      const source = entriesFor(scope);

      const body: ListJSON = { entries: filtered(source, url), has_more: false, scope };

      return HttpResponse.json(body);
    }),

    http.get('/v1/logs/facets', async ({ request }) => {
      await delay(20);
      const url = new URL(request.url);
      const scope = scopeOf(url);

      const body: FacetsJSON = {
        actions: scope === 'instance' ? [{ value: 'admin_action', count: 1 }] : ACTIONS,
        results: RESULTS,
        scope,
      };

      return HttpResponse.json(body);
    }),

    http.get('/v1/logs/volume', async ({ request }) => {
      await delay(20);
      const url = new URL(request.url);
      const scope = scopeOf(url);
      const by = url.searchParams.get('by') ?? 'result';
      const source = filtered(entriesFor(scope), url);

      const body: VolumeJSON = volumeFor(source, by, scope);

      return HttpResponse.json(body);
    }),
  ];
}

const BUCKET_MS = 60_000;

function volumeFor(entries: EntryJSON[], by: string, scope: ActivityScope = 'personal'): VolumeJSON {
  const buckets = new Map<number, Record<string, number>>();

  for (const entry of entries) {
    const start = Math.floor((entry.created_at ?? 0) / BUCKET_MS) * BUCKET_MS;
    const key = seriesKey(entry, by);
    const counts = buckets.get(start) ?? {};
    counts[key] = (counts[key] ?? 0) + 1;
    buckets.set(start, counts);
  }

  const starts = [...buckets.keys()].sort((a, b) => a - b);
  const totals = new Map<string, number>();
  for (const counts of buckets.values()) {
    for (const [key, count] of Object.entries(counts)) {
      totals.set(key, (totals.get(key) ?? 0) + count);
    }
  }

  const series = [...totals.entries()].sort((a, b) => b[1] - a[1]).map(([key]) => key);

  return {
    scope,
    by,
    bucket_ms: BUCKET_MS,
    series,
    buckets: starts.map((start) => {
      const counts = buckets.get(start) ?? {};
      const total = Object.values(counts).reduce((sum, n) => sum + n, 0);

      return { start, end: start + BUCKET_MS, counts, total };
    }),
    max: Math.max(0, ...starts.map((start) => Object.values(buckets.get(start) ?? {}).reduce((sum, n) => sum + n, 0))),
    total: entries.length,
  };
}

function seriesKey(entry: EntryJSON, by: string): string {
  switch (by) {
    case 'action':
      return entry.action ?? 'unknown';
    case 'actor':
      return entry.actor ?? 'unknown';
    case 'resource_type':
      return entry.resource_type || 'unknown';
    default:
      return entry.result || 'unknown';
  }
}
