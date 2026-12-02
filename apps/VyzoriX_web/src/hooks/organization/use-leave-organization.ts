import { useMutation, useQueryClient } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';

export function useLeaveOrganization() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (organizationId: string) =>
      customAxios<{ message?: string }>({
        url: `/organizations/${encodeURIComponent(organizationId)}/leave`,
        method: 'POST',
      }),
    onSuccess: async () => {

      await queryClient.invalidateQueries({ queryKey: ['/organizations'] });
      await queryClient.invalidateQueries();
    },
  });
}
