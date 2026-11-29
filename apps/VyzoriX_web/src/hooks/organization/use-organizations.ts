import {
  useGetOrganizations,
  usePostOrganizations,
  useGetOrganizationsId,
  usePatchOrganizationsId,
  useDeleteOrganizationsId,
  usePostOrganizationsIdPause,
  usePostOrganizationsIdResume,
} from '@/generated-rq/organizations/organization-management';

export function useOrganizations() {
  return useGetOrganizations();
}

export function useCreateOrganization() {
  return usePostOrganizations();
}

export function useOrganization(id: string | undefined) {
  return useGetOrganizationsId(id ?? '', { query: { enabled: id !== undefined } });
}

export function useUpdateOrganization() {
  return usePatchOrganizationsId();
}

export function useDeleteOrganization() {
  return useDeleteOrganizationsId();
}

export function usePauseOrganization() {
  return usePostOrganizationsIdPause();
}

export function useResumeOrganization() {
  return usePostOrganizationsIdResume();
}

export function useOrgLifecycleChange() {
  const pause = usePostOrganizationsIdPause();
  const resume = usePostOrganizationsIdResume();

  return {
    setPaused: async (orgId: string, paused: boolean) => {
      if (paused) {
        await pause.mutateAsync({ id: orgId });
      } else {
        await resume.mutateAsync({ id: orgId });
      }
    },
    isPausing: pause.isPending,
    isResuming: resume.isPending,
  };
}
