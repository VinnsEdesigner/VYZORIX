import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  getInstanceAdmins,
  getGetInstanceAdminsQueryKey,
  getInstanceUsersLookup,
  getGetInstanceUsersLookupQueryKey,
  putInstanceUsersIdInstanceRole,
  postInstanceAdmins,
} from '@/generated-rq/instance/instance';
import type {
  GrantInstanceRoleRequest,
  InstanceUser,
  InstanceUserListResult,
  UpdateInstanceRoleRequest,
} from '@vyzorix/api-client';

export const INSTANCE_ROLE_ADMIN = 'instance_admin';
export const INSTANCE_ROLE_NONE = 'none';
export const INSTANCE_ROLE_VIEWER = 'instance_viewer';

export interface InstanceUserRow {
  id: string;
  email: string;
  name: string;
  instanceRole: string;
  disabled: boolean;
}

function rowFromWire(u: InstanceUser): InstanceUserRow {
  return {
    id: u.id ?? '',
    email: u.email ?? '',
    name: u.name ?? '',
    instanceRole: u.instance_role ?? INSTANCE_ROLE_NONE,
    disabled: Boolean(u.disabled),
  };
}

export function useInstanceAdmins(enabled = true) {
  const query = useQuery({
    queryKey: getGetInstanceAdminsQueryKey(),
    queryFn: () => getInstanceAdmins(),
    enabled,
  });

  const wire = query.data as InstanceUserListResult | undefined;
  const users: InstanceUserRow[] = (wire?.users ?? []).map(rowFromWire);

  return { ...query, users };
}

export function useLookupInstanceUser(email: string, name: string) {
  const ready = email.trim() !== '' && name.trim() !== '';

  return useQuery({
    queryKey: getGetInstanceUsersLookupQueryKey({ email, name }),
    queryFn: () => getInstanceUsersLookup({ email, name }),
    enabled: ready,
    retry: false,
  });
}

export function useSetInstanceRole() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, role }: { id: string; role: string }) => {
      const body: UpdateInstanceRoleRequest = { role };

      return putInstanceUsersIdInstanceRole(id, body);
    },
    onSuccess: () => {

      void queryClient.invalidateQueries({ queryKey: getGetInstanceAdminsQueryKey() });
    },
  });
}

export function useGrantInstanceRole() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (body: GrantInstanceRoleRequest) => postInstanceAdmins(body),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: getGetInstanceAdminsQueryKey() });
    },
  });
}
