import { useMutation, useQueryClient } from '@tanstack/react-query';
import { restClient } from '@vyzorix/api-client';
import {
  getGetAuthApiKeysQueryKey,
  useGetAuthApiKeys,
  usePostAuthApiKeys,
  useGetAuthApiKeysKeyId,
  usePatchAuthApiKeysKeyId,
  useDeleteAuthApiKeysKeyId,
  usePostAuthApiKeysKeyIdRotate,
} from '@/generated-rq/api-keys/user-api-keys';

export type { APIKey, CreateAPIKeyRequest } from '@vyzorix/api-client';

export interface ApiKeyParams {
  page?: number;
  limit?: number;
}

export function useApiKeys(params?: ApiKeyParams) {
  return useGetAuthApiKeys({ page: params?.page, limit: params?.limit });
}

export function useApiKey(id: string | undefined) {
  return useGetAuthApiKeysKeyId(id ?? '', { query: { enabled: id !== undefined } });
}

export function useCreateApiKey() {
  return usePostAuthApiKeys();
}

export function useUpdateApiKey() {
  return usePatchAuthApiKeysKeyId();
}

export function useRevokeApiKey() {
  return useDeleteAuthApiKeysKeyId();
}

export function useRotateApiKey() {
  return usePostAuthApiKeysKeyIdRotate();
}

export function useDeleteApiKeyPermanently() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ keyId }: { keyId: string }) =>
      restClient.delete<void>(`/v1/auth/api-keys/${keyId}/permanent`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: getGetAuthApiKeysQueryKey() }),
  });
}
