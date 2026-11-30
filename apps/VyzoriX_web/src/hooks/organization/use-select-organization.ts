import { useQueryClient } from '@tanstack/react-query';
import { usePostAuthOrganizationsSelect } from '@/generated-rq/auth/auth-session';
import { useAuthStore } from '@/stores';

/**
 * Switch the active organisation the way the server expects.
 *
 * The client cannot just swap the X-Organization-ID header: OrganizationContext
 * resolves the authoritative org from the session and rejects a header that
 * disagrees with it ("organization does not match the authenticated credential").
 * So the session is updated first through POST /v1/auth/organizations/select, and
 * only then does the local context follow. Doing it in the other order 400s every
 * request until the next login.
 */
export function useSelectOrganization() {
  const select = usePostAuthOrganizationsSelect();
  const setOrganization = useAuthStore((s) => s.setOrganization);
  const queryClient = useQueryClient();

  return {
    selectOrganization: async (organizationId: string) => {
      await select.mutateAsync({ data: { organization_id: organizationId } });
      setOrganization(organizationId);
      // Every generated query key is prefixed with the org id, so the cache for
      // the previous tenant is simply no longer addressable; a full invalidate
      // keeps hand-written keys honest too.
      await queryClient.invalidateQueries();
    },
    isSelecting: select.isPending,
  };
}
