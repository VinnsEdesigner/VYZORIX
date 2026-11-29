import type { LocalStoreRepository } from '@/lib/local-store';

export const ORG_POLICY_CACHE_TTL_MS = 10 * 60_000;

const TABLE = 'org_policy';

interface CachedRow {
  organization_id: string;
  payload: string;
  fetched_at: number;
}

export interface CachedOrgPolicy {
  policy: Record<string, unknown>;
  defaults: Record<string, unknown>;
}

function isFresh(row: CachedRow, now: number): boolean {
  return now - row.fetched_at <= ORG_POLICY_CACHE_TTL_MS;
}

export async function readCachedPolicy(
  store: LocalStoreRepository | null,
  organizationId: string,
): Promise<CachedOrgPolicy | undefined> {
  if (!store || !organizationId) return undefined;

  try {
    const rows = await store.select<CachedRow>(TABLE, {
      where: { organization_id: organizationId },
      limit: 1,
    });

    const row = rows[0];
    if (!row || !isFresh(row, Date.now())) return undefined;

    return JSON.parse(row.payload) as CachedOrgPolicy;
  } catch {
    return undefined;
  }
}

export async function writeCachedPolicy(
  store: LocalStoreRepository | null,
  organizationId: string,
  value: CachedOrgPolicy,
): Promise<void> {
  if (!store || !organizationId) return;

  try {
    await store.upsert(TABLE, [
      {
        organization_id: organizationId,
        fetched_at: Date.now(),
        payload: JSON.stringify(value),
      },
    ]);
  } catch {

    void 0;
  }
}

export async function dropCachedPolicy(
  store: LocalStoreRepository | null,
  organizationId: string,
): Promise<void> {
  if (!store || !organizationId) return;

  try {
    await store.deleteByKeys(TABLE, [organizationId]);
  } catch {

    void 0;
  }
}
