import { useQuery } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';
import { useCurrentOrganizationId } from '@/hooks/_shared';

export type SearchResultType = 'device' | 'member' | 'command' | 'event' | 'update';

export interface SearchResult {
  type: string;
  id: string;
  title: string;
  snippet?: string;
  org_id?: string;
  status?: string;
  tags?: string[];
}

interface SearchResponse {
  results: SearchResult[];
  query: string;
}

/** Below this length a prefix match returns most of the table, which is noise. */
export const MIN_SEARCH_LENGTH = 2;

export interface UseSearchOptions {
  /** Restrict to one resource type; omit for every type. */
  type?: SearchResultType;
  limit?: number;
  enabled?: boolean;
}

/**
 * Cross-resource search against `GET /v1/search`.
 *
 * The endpoint is organisation-scoped by the X-Organization-ID header, so the
 * query key carries the organisation id: switching organisation starts a fresh
 * query instead of serving the previous tenant's cached hits.
 */
export function useSearch(query: string, options: UseSearchOptions = {}) {
  const organizationId = useCurrentOrganizationId();
  const trimmed = query.trim();
  const limit = options.limit ?? 20;

  return useQuery({
    queryKey: ['search', organizationId, trimmed, options.type ?? 'all', limit],
    enabled:
      (options.enabled ?? true) && Boolean(organizationId) && trimmed.length >= MIN_SEARCH_LENGTH,
    staleTime: 30_000,
    retry: false,
    queryFn: async ({ signal }) => {
      const response = await customAxios<SearchResponse>({
        url: '/search',
        method: 'GET',
        params: { q: trimmed, type: options.type, limit },
        signal,
      });

      return response.results ?? [];
    },
  });
}
