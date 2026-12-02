import { useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import {
  getGetOrganizationsIdPolicyQueryKey,
  useGetOrganizationsIdPolicy,
  usePatchOrganizationsIdPolicy,
} from '@/generated-rq/organizations/organization-management';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { useLocalStore } from '@/hooks/_shared/use-local-store';
import {
  ORG_POLICY_CACHE_TTL_MS,
  dropCachedPolicy,
  readCachedPolicy,
  writeCachedPolicy,
} from '@/lib/organization/org-policy-cache';

export interface ScheduleWindow {
  days: number[];

  startMinute: number;
  endMinute: number;
}

export interface CapabilitySchedule {
  mode: 'forever' | 'windowed';
  windows: ScheduleWindow[];
  zone?: string;
}

export const CAPABILITY_UI = [
  {
    action: 'devices.shell.write',
    slug: 'terminal',
    title: 'Interactive terminal',
    summary: 'A live shell on a device, and the recordings of those sessions.',
    description:
      'An interactive terminal is a live, stateful shell on the device. Anything typed runs with the device’s own permissions, the output streams back as it happens, and the session is recorded. Switching it off closes the terminal and removes access to past recordings, for every member whatever their role.',
  },
  {
    action: 'devices.commands.write',
    slug: 'commands',
    title: 'Device commands',
    summary: 'Sending one-off instructions to a device and reading their results.',
    description:
      'A command is a single instruction handed to a device and answered once: read its status, wake it, or run one shell command and return the output. It is not a live session — the instruction is authorised, signed and delivered, then the device reports back. Switching commands off stops every member sending new ones. Commands already dispatched are not recalled.',
  },
  {
    action: 'devices.usb.write',
    slug: 'usb',
    title: 'External device access',
    summary: 'Reading, writing and flashing hardware attached to a device.',
    description:
      'This covers the USB session on a device’s OTG bus: whatever is plugged in can be read, written and flashed from the console. It is the capability that crosses from the device’s own filesystem onto external hardware, so it is the one to close where attached devices are not permitted. Switching it off withdraws the session; a device already attested is not detached.',
  },
  {
    action: 'devices.notifications.read',
    slug: 'device-notifications',
    title: 'Device notifications',
    summary: 'Online, offline, registration and command-failure notifications.',
    description:
      'These are the device lifecycle messages the console shows for a device: it came online or went offline, a registration is waiting for approval, or a command failed. Switching them off suppresses delivery for every member in the organisation, whatever their role. The device keeps reporting; only the notification is withheld.',
  },
] as const;

export type CapabilityAction = (typeof CAPABILITY_UI)[number]['action'];

export function capabilityByAction(action: string) {
  return CAPABILITY_UI.find((capability) => capability.action === action);
}

export function capabilityBySlug(slug: string) {
  return CAPABILITY_UI.find((capability) => capability.slug === slug);
}

function readSchedules(source: Record<string, unknown>): Record<string, CapabilitySchedule> {
  const raw = source['capability_schedules'];
  if (!raw || typeof raw !== 'object') return {};

  const out: Record<string, CapabilitySchedule> = {};

  for (const [action, value] of Object.entries(raw as Record<string, unknown>)) {
    if (!value || typeof value !== 'object') continue;

    const schedule = value as Partial<CapabilitySchedule>;
    out[action] = {
      mode: schedule.mode === 'windowed' ? 'windowed' : 'forever',
      windows: Array.isArray(schedule.windows) ? schedule.windows : [],
      zone: typeof schedule.zone === 'string' ? schedule.zone : undefined,
    };
  }

  return out;
}

function readStringList(source: Record<string, unknown>, key: string): string[] {
  const value = source[key];
  if (!Array.isArray(value)) return [];
  return value.filter((item): item is string => typeof item === 'string');
}

export function useOrgPolicy() {
  const organizationId = useCurrentOrganizationId();
  const store = useLocalStore();
  const queryClient = useQueryClient();

  const queryKey = getGetOrganizationsIdPolicyQueryKey(organizationId ?? '');

  const query = useGetOrganizationsIdPolicy(organizationId ?? '', {
    query: {
      enabled: Boolean(organizationId),

      staleTime: ORG_POLICY_CACHE_TTL_MS,
    },
  });

  useEffect(() => {
    if (!organizationId) return;

    let cancelled = false;
    void readCachedPolicy(store, organizationId).then((cached) => {
      if (cancelled || !cached) return;
      if (queryClient.getQueryData(queryKey) === undefined) {
        queryClient.setQueryData(queryKey, cached as never);
      }
    });

    return () => {
      cancelled = true;
    };
  }, [organizationId, store, queryClient]);

  useEffect(() => {
    if (!organizationId || !query.isSuccess || !query.data) return;

    void writeCachedPolicy(store, organizationId, {
      policy: (query.data.policy ?? {}) as Record<string, unknown>,
      defaults: (query.data.defaults ?? {}) as Record<string, unknown>,
    });
  }, [organizationId, query.isSuccess, query.data, store]);

  const policy = (query.data?.policy ?? {}) as Record<string, unknown>;

  return {
    organizationId,
    policy,
    defaults: (query.data?.defaults ?? {}) as Record<string, unknown>,

    disabledCapabilities: readStringList(policy, 'disabled_capabilities'),

    schedules: readSchedules(policy),
    isLoading: !organizationId || query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: query.refetch,
  };
}

export function useUpdateOrgCapabilities() {
  const organizationId = useCurrentOrganizationId();
  const mutation = usePatchOrganizationsIdPolicy();
  const queryClient = useQueryClient();
  const store = useLocalStore();

  return {
    saveCapability: async (
      action: string,
      schedule: CapabilitySchedule | null,
      allSchedules: Record<string, CapabilitySchedule>,
    ) => {
      if (!organizationId) throw new Error('no organization selected');

      const nextSchedules = { ...allSchedules };
      if (schedule) nextSchedules[action] = schedule;
      else delete nextSchedules[action];

      await mutation.mutateAsync({
        id: organizationId,
        data: {
          policy: {
            disabled_capabilities: Object.entries(nextSchedules)
              .filter(([, value]) => value.mode === 'forever')
              .map(([key]) => key),
            capability_schedules: nextSchedules,
          },
        } as never,
      });

      void queryClient.invalidateQueries({
        queryKey: getGetOrganizationsIdPolicyQueryKey(organizationId),
      });

      void dropCachedPolicy(store, organizationId);
    },
    isSaving: mutation.isPending,
    isError: mutation.isError,
  };
}

export const MEMBERSHIP_UI = [
  {
    key: 'mfa_required',
    title: 'Require two-factor authentication',
    summary: 'Members must enrol a second factor before this organisation is placed on a session.',
    description:
      'When this is on, a member who has not enrolled a second factor cannot open a session and access this organisation. The login still succeeds — their account exists — but this organisation won’t be placed on their session until they enrol.',
  },
  {
    key: 'invitation_expiry_days',
    title: 'Invitation expiry',
    summary: 'How long an invitation link stays usable.',
    description:
      'An invitation is a single-use link that adds a member when accepted. This sets how many days it stays valid. Invitations already sent keep the expiry they were created with, so shortening this never invalidates a link someone already holds.',
  },
  {
    key: 'allowed_invitation_domains',
    title: 'Allowed invitation domains',
    summary: 'Restrict invitations to your own email domains.',
    description:
      'When set, an invitation may only be sent to an address in one of these domains — useful for keeping a tenant to a single company. An empty list allows any domain. The whole domain is matched, so “acme.io” does not admit “evil-acme.io” or “acme.io.attacker.net”.',
  },
  {
    key: 'auto_suspend_after',
    title: 'Lock out after failed logins',
    summary: 'How many consecutive failures lock a member out of this organisation.',
    description:
      'After this many consecutive failed logins, access to this organisation is locked for one hour. The lock lifts on its own — nothing needs reinstating — and the member keeps their access to any other organisation they belong to.',
  },
] as const;

export type MembershipKey = (typeof MEMBERSHIP_UI)[number]['key'];

export function membershipByKey(key: string) {
  return MEMBERSHIP_UI.find((entry) => entry.key === key);
}

function readInt(source: Record<string, unknown>, key: string, fallback: number): number {
  const value = source[key];
  if (typeof value === 'number' && Number.isFinite(value)) return value;
  return fallback;
}

export function useMembershipPolicy() {
  const { policy, organizationId, isLoading, isError, error, refetch } = useOrgPolicy();

  return {
    organizationId,
    mfaRequired: policy['mfa_required'] === true,
    invitationExpiryDays: readInt(policy, 'invitation_expiry_days', 7),
    allowedInvitationDomains: readStringList(policy, 'allowed_invitation_domains'),
    autoSuspendAfter: readInt(policy, 'auto_suspend_after', 5),
    isLoading,
    isError,
    error,
    refetch,
  };
}

export function useUpdateMembershipPolicy() {
  const organizationId = useCurrentOrganizationId();
  const mutation = usePatchOrganizationsIdPolicy();
  const queryClient = useQueryClient();
  const store = useLocalStore();

  return {
    saveKey: async (key: string, value: unknown) => {
      if (!organizationId) throw new Error('no organization selected');

      await mutation.mutateAsync({
        id: organizationId,
        data: { policy: { [key]: value } } as never,
      });

      void queryClient.invalidateQueries({
        queryKey: getGetOrganizationsIdPolicyQueryKey(organizationId),
      });
      void dropCachedPolicy(store, organizationId);
    },
    isSaving: mutation.isPending,
    isError: mutation.isError,
  };
}

export const RETENTION_UI = [
  {
    key: 'telemetry_retention_days',
    title: 'Telemetry retention',
    summary: 'How long metrics and telemetry collected from devices are kept.',
    description:
      'Telemetry is the periodic metrics a device reports — load, memory, storage, battery. This sets how many days of it this organisation keeps. Anything older is deleted by a scheduled sweep, per organisation, so one tenant\u2019s cleanup never touches another\u2019s rows.',
    max: 3650,
  },
  {
    key: 'audit_retention_days',
    title: 'Activity log retention',
    summary: 'How long the record of who changed what is kept.',
    description:
      'The activity log records who changed what and when. This sets how many days of it this organisation keeps. A value shorter than the deployment\u2019s own minimum is refused, so a tenant cannot erase its trail faster than policy allows; 0 keeps it indefinitely.',
    max: 3650,
  },
  {
    key: 'log_retention_days',
    title: 'Device log retention',
    summary: 'How long log lines collected from devices are kept.',
    description:
      'Device logs are the output the device forwards — app output, command results, diagnostics. This sets how many days of them this organisation keeps. Anything older is deleted by the same scheduled sweep.',
    max: 3650,
  },
] as const;

export type RetentionKey = (typeof RETENTION_UI)[number]['key'];

export function retentionByKey(key: string) {
  return RETENTION_UI.find((entry) => entry.key === key);
}

export const AUDIT_RETENTION_FLOOR_DAYS = 7;

export function useRetentionPolicy() {
  const { policy, isLoading, isError, error, refetch } = useOrgPolicy();

  return {
    telemetryRetentionDays: readInt(policy, 'telemetry_retention_days', 0),
    auditRetentionDays: readInt(policy, 'audit_retention_days', 0),
    logRetentionDays: readInt(policy, 'log_retention_days', 0),
    isLoading,
    isError,
    error,
    refetch,
  };
}

export const NOTIFICATION_POLICY_UI = [
  {
    key: 'notify_severity_floor',
    title: 'Notification severity floor',
    summary: 'The lowest severity this organisation delivers, on every channel.',
    description:
      'Notifications below this severity are not delivered on any channel \u2014 email, push, Slack or webhook alike. The floor suppresses; it never escalates. A floor of Critical still delivers Critical and drops Warning and Info. Raising it is how an organisation stops being told about routine online/offline churn while still hearing about an outage.',
  },
] as const;

export type NotificationPolicyKey = (typeof NOTIFICATION_POLICY_UI)[number]['key'];

export function notificationPolicyByKey(key: string) {
  return NOTIFICATION_POLICY_UI.find((entry) => entry.key === key);
}

export const SEVERITY_FLOOR_OPTIONS = [
  { value: 'info', label: 'Info', hint: 'Deliver everything, including a device coming online.' },
  { value: 'warning', label: 'Warning', hint: 'Drop routine info; keep warnings and critical alerts.' },
  { value: 'critical', label: 'Critical', hint: 'Only the events that mean something is broken.' },
] as const;

export type SeverityFloor = (typeof SEVERITY_FLOOR_OPTIONS)[number]['value'];

export function useNotificationPolicy() {
  const { policy, isLoading, isError, error, refetch } = useOrgPolicy();

  const raw = policy['notify_severity_floor'];

  return {
    severityFloor: (raw === 'warning' || raw === 'critical' ? raw : 'info') as SeverityFloor,
    isLoading,
    isError,
    error,
    refetch,
  };
}

export function useUpdateOrgPolicy() {
  const organizationId = useCurrentOrganizationId();
  const mutation = usePatchOrganizationsIdPolicy();
  const queryClient = useQueryClient();
  const store = useLocalStore();

  return {
    saveKey: async (key: string, value: unknown) => {
      if (!organizationId) throw new Error('no organization selected');

      await mutation.mutateAsync({
        id: organizationId,
        data: { policy: { [key]: value } } as never,
      });

      void queryClient.invalidateQueries({
        queryKey: getGetOrganizationsIdPolicyQueryKey(organizationId),
      });
      void dropCachedPolicy(store, organizationId);
    },
    isSaving: mutation.isPending,
    isError: mutation.isError,
  };
}
