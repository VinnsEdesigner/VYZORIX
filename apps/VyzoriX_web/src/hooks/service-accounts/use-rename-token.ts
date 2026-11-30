import { useMutation } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';
import type { ServiceAccountToken } from '@vyzorix/api-client';

/**
 * Rename a service-account token.
 *
 * The token PATCH endpoint is shared with the role editor: a body carrying only
 * `name` is a rename, and the server leaves the roles untouched. That keeps one
 * endpoint per token resource, and makes it impossible to drop a token's
 * permissions by renaming it.
 *
 * Hand-written because orval has not generated a `name` field for that request
 * yet; the shape is the same one the generated function posts.
 */
export function useRenameServiceAccountToken() {
  return useMutation({
    mutationFn: async ({ id, tokenId, name }: { id: string; tokenId: string; name: string }) =>
      customAxios<ServiceAccountToken>({
        url: `/service-accounts/${encodeURIComponent(id)}/tokens/${encodeURIComponent(tokenId)}`,
        method: 'PATCH',
        data: { name },
      }),
  });
}
