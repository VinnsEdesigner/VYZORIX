import type { EntryJSON, FacetJSON, FacetsJSON, ListJSON, VolumeJSON } from '../../generated/vyzorixUpdateServerAPI.schemas';

/** Which slice of the activity log a read covers. Mirrors the server's scope values. */
export const LOG_SCOPES = ['personal', 'organization', 'instance'] as const;
export type LogScope = (typeof LOG_SCOPES)[number];

export function isLogScope(value: string | undefined): value is LogScope {
  return value === 'personal' || value === 'organization' || value === 'instance';
}

export interface ActivityEntry {
  id: string;
  createdAt: Date;
  action: string;
  /** The human-readable sentence the server composed for this entry. */
  message: string;
  result: string;
  actor: string;
  actorType: string;
  resourceType: string;
  resourceId: string;
  ipAddress: string;
  traceId: string;
  metadata: Record<string, string>;
}

function toDate(ms: number | null | undefined): Date {
  return new Date(ms ?? 0);
}

export function entryFromWire(wire: EntryJSON): ActivityEntry {
  return {
    id: wire.id ?? '',
    createdAt: toDate(wire.created_at),
    action: wire.action ?? '',
    message: wire.message ?? '',
    result: wire.result ?? '',
    actor: wire.actor ?? '',
    actorType: wire.actor_type ?? '',
    resourceType: wire.resource_type ?? '',
    resourceId: wire.resource_id ?? '',
    ipAddress: wire.ip_address ?? '',
    traceId: wire.trace_id ?? '',
    metadata: (wire.metadata as Record<string, string> | undefined) ?? {},
  };
}

export interface ActivityPage {
  entries: ActivityEntry[];
  nextBefore: number | null;
  hasMore: boolean;
  scope: LogScope;
}

export function pageFromWire(wire: ListJSON | undefined): ActivityPage {
  return {
    entries: (wire?.entries ?? []).map(entryFromWire),
    nextBefore: wire?.next_before ?? null,
    hasMore: wire?.has_more ?? false,
    scope: isLogScope(wire?.scope) ? wire.scope : 'personal',
  };
}

export interface FacetCount {
  value: string;
  count: number;
}

export interface ActivityFacets {
  actions: FacetCount[];
  results: FacetCount[];
}

function facetsFromWire(list: FacetJSON[] | undefined): FacetCount[] {
  return (list ?? []).map((f) => ({ value: f.value ?? '', count: f.count ?? 0 }));
}

export function activityFacetsFromWire(wire: FacetsJSON | undefined): ActivityFacets {
  return {
    actions: facetsFromWire(wire?.actions),
    results: facetsFromWire(wire?.results),
  };
}

/**
 * resultTone maps a result to a semantic tone the console already has a colour for, so a
 * row's badge and a chart's segment agree.
 */
export function resultTone(result: string): 'success' | 'warning' | 'error' | 'secondary' {
  switch (result) {
    case 'success':
      return 'success';
    case 'blocked':
      return 'warning';
    case 'failure':
      return 'error';
    default:
      return 'secondary';
  }
}

/**
 * actionLabel turns an audit action identifier into a readable phrase.
 *
 * The server stores a stable identifier (login_success); a person reads a sentence. A label
 * is derived here rather than stored, so a new action needs no migration to read well.
 */
export function actionLabel(action: string): string {
  if (!action) return 'Unknown action';

  return action.replace(/_/g, ' ').replace(/^\w/, (c) => c.toUpperCase());
}

/** Which dimension the volume histogram splits its series by. */
export const VOLUME_DIMENSIONS = ['result', 'action', 'actor', 'resource_type'] as const;
export type VolumeDimension = (typeof VOLUME_DIMENSIONS)[number];

export const VOLUME_DIMENSION_LABELS: Record<VolumeDimension, string> = {
  result: 'Result',
  action: 'Action',
  actor: 'Actor',
  resource_type: 'Resource type',
};

export interface VolumeBucket {
  /** Bucket start, epoch-millis. */
  start: number;
  end: number;
  counts: Record<string, number>;
  total: number;
}

export interface ActivityVolume {
  by: VolumeDimension;
  bucketMs: number;
  series: string[];
  buckets: VolumeBucket[];
  max: number;
  total: number;
}

function isVolumeDimension(value: string | undefined): value is VolumeDimension {
  return value !== undefined && (VOLUME_DIMENSIONS as readonly string[]).includes(value);
}

/**
 * activityVolumeFromWire normalises the histogram. Every field is optional on the wire, so a
 * missing value falls back to an empty shape rather than leaking `undefined` into the chart.
 */
export function activityVolumeFromWire(wire: VolumeJSON | undefined): ActivityVolume {
  return {
    by: isVolumeDimension(wire?.by) ? wire.by : 'result',
    bucketMs: wire?.bucket_ms ?? 0,
    series: wire?.series ?? [],
    buckets: (wire?.buckets ?? []).map((bucket) => ({
      start: bucket.start ?? 0,
      end: bucket.end ?? 0,
      counts: (bucket.counts as Record<string, number> | undefined) ?? {},
      total: bucket.total ?? 0,
    })),
    max: wire?.max ?? 0,
    total: wire?.total ?? 0,
  };
}
