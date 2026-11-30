import { useMutation, useQueryClient } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';

/**
 * Leave an organisation.
 *
 * The server archives the membership rather than deleting it, so the
 * organisation keeps its records and a later invitation restores the same
 * membership. The client therefore only has to drop the organisation from the
 * list and move to another one.
 */
export function useLeaveOrganization() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (organizationId: string) =>
      customAxios<{ message?: string }>({
        url: `/organizations/${encodeURIComponent(organizationId)}/leave`,
        method: 'POST',
      }),
    onSuccess: async () => {
      // The org list is instance-scoped (not org-keyed), so invalidating it is
      // what removes the row from the picker.
      await queryClient.invalidateQueries({ queryKey: ['/organizations'] });
      await queryClient.invalidateQueries();
    },
  });
}
