import { useMutation } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';
import type { ServiceAccountToken } from '@vyzorix/api-client';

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
