import { useEffect, useState } from 'react';
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import {
  getLogs,
  getLogsFacets,
  getLogsVolume,
  getGetLogsQueryKey,
  getGetLogsFacetsQueryKey,
  getGetLogsVolumeQueryKey,
} from '@/generated-rq/logs/logs';
import {
  activityFacetsFromWire,
  activityVolumeFromWire,
  pageFromWire,
  type ActivityFacets,
  type ActivityPage,
  type ActivityVolume,
  type LogScope,
  type VolumeDimension,
} from '@vyzorix/api-client';
import { useCurrentOrganizationId } from '@/hooks/_shared';

export interface ActivityLogFilters {
  action?: string;
  result?: string;
  search?: string;
}

function useDebounced<T>(value: T, delayMs = 300): T {
  const [settled, setSettled] = useState(value);

  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delayMs);

    return () => clearTimeout(timer);
  }, [value, delayMs]);

  return settled;
}

function useSettledFilters(filters: ActivityLogFilters): ActivityLogFilters {
  const search = useDebounced(filters.search ?? '');

  return { ...filters, search };
}

function toParams(scope: LogScope, filters: ActivityLogFilters, before?: number) {
  return {
    scope,
    limit: 50,
    ...(before ? { before } : {}),
    ...(filters.action ? { action: filters.action } : {}),
    ...(filters.result ? { result: filters.result } : {}),
    ...(filters.search ? { search: filters.search } : {}),
  };
}

export function useActivityLog(scope: LogScope, filters: ActivityLogFilters = {}) {
  const organizationId = useCurrentOrganizationId();
  const enabled = scope === 'personal' || scope === 'instance' || organizationId !== null;
  const settled = useSettledFilters(filters);

  const query = useInfiniteQuery({
    queryKey: getGetLogsQueryKey(toParams(scope, settled)),
    queryFn: ({ pageParam }) => getLogs(toParams(scope, settled, pageParam)),
    initialPageParam: undefined as number | undefined,
    getNextPageParam: (lastPage) => {
      const page = pageFromWire(lastPage);

      return page.hasMore && page.nextBefore ? page.nextBefore : undefined;
    },
    enabled,
  });

  const pages: ActivityPage[] = (query.data?.pages ?? []).map(pageFromWire);
  const entries = pages.flatMap((page) => page.entries);

  return { ...query, entries, pageCount: pages.length };
}

export function useActivityFacets(scope: LogScope, filters: ActivityLogFilters = {}) {
  const organizationId = useCurrentOrganizationId();
  const enabled = scope === 'personal' || scope === 'instance' || organizationId !== null;
  const settled = useSettledFilters(filters);

  const query = useQuery({
    queryKey: getGetLogsFacetsQueryKey(toParams(scope, settled)),
    queryFn: () => getLogsFacets(toParams(scope, settled)),
    enabled,
  });

  const facets: ActivityFacets = activityFacetsFromWire(query.data);

  return { ...query, facets };
}

export type {
  ActivityEntry,
  ActivityFacets,
  ActivityPage,
  ActivityVolume,
  LogScope,
  VolumeBucket,
  VolumeDimension,
} from '@vyzorix/api-client';
export {
  actionLabel,
  resultTone,
  LOG_SCOPES,
  isLogScope,
  VOLUME_DIMENSIONS,
  VOLUME_DIMENSION_LABELS,
} from '@vyzorix/api-client';

export function useActivityVolume(
  scope: LogScope,
  filters: ActivityLogFilters,
  window: { from?: number; to?: number; by?: VolumeDimension },
) {
  const organizationId = useCurrentOrganizationId();
  const enabled = scope === 'personal' || scope === 'instance' || organizationId !== null;
  const settled = useSettledFilters(filters);

  const params = {
    scope,
    ...(window.from ? { from: window.from } : {}),
    ...(window.to ? { to: window.to } : {}),
    ...(window.by ? { by: window.by } : {}),
    ...(settled.action ? { action: settled.action } : {}),
    ...(settled.result ? { result: settled.result } : {}),
    ...(settled.search ? { search: settled.search } : {}),
  };

  const query = useQuery({
    queryKey: getGetLogsVolumeQueryKey(params),
    queryFn: () => getLogsVolume(params),
    enabled,
  });

  const volume: ActivityVolume = activityVolumeFromWire(query.data);

  return { ...query, volume };
}
