import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import {
  Button,
  Icon,
  LoadingPlaceholder,
  Tag,
  useStyles2,
  type IconName,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { eventsOf, useEventsByType, useRecentEvents, type DeviceEventLike } from '@/hooks/events';
import { useDeviceNotificationHistory } from '@/hooks/settings';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { useDevices } from '@/hooks/device';
import { formatTimestamp } from '@/lib/preferences/format';
import { NotificationEmpty } from '@/ui/pages/notifications/notification-empty';

const LIFECYCLE_TYPES = [
  'REGISTRATION',
  'REGISTRATION_REQUEST',
  'DEREGISTRATION',
  'DEVICE_ONLINE',
  'DEVICE_OFFLINE',
] as const;

type LifecycleType = (typeof LIFECYCLE_TYPES)[number];

interface TypeMeta {
  label: string;
  icon: IconName;
}

const TYPE_META: Record<LifecycleType, TypeMeta> = {
  REGISTRATION: { label: 'Registered', icon: 'user-plus' },
  REGISTRATION_REQUEST: { label: 'Asked to register', icon: 'bell' },
  DEREGISTRATION: { label: 'Deregistered', icon: 'log-out' },
  DEVICE_ONLINE: { label: 'Came online', icon: 'wifi' },
  DEVICE_OFFLINE: { label: 'Went offline', icon: 'wifi-off' },
};

function isLifecycleType(value: string): value is LifecycleType {
  return (LIFECYCLE_TYPES as readonly string[]).includes(value);
}

function getStyles(theme: VyzorixTheme) {
  return {
    wrap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
    tabs: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(1) }),
    tab: css({
      display: 'inline-flex',
      alignItems: 'center',
      gap: theme.spacing(0.5),
      padding: `${theme.spacing(0.5)} ${theme.spacing(1.25)}`,
      borderRadius: theme.shape.radius.sm,
      border: `1px solid ${theme.colors.border.weak}`,
      background: 'transparent',
      color: theme.colors.text.secondary,
      fontFamily: 'inherit',
      fontSize: theme.typography.sm.fontSize,
      cursor: 'pointer',
      '&[aria-pressed="true"]': {
        background: theme.colors.accent.main,
        borderColor: theme.colors.accent.main,
        color: theme.colors.accent.contrastText,
      },
    }),
    list: css({ display: 'flex', flexDirection: 'column' }),
    row: css({
      display: 'flex',
      alignItems: 'center',
      gap: theme.spacing(1.5),
      padding: theme.spacing(1.5),
      borderBottom: `1px solid ${theme.colors.border.weak}`,
      textDecoration: 'none',
      color: 'inherit',
      '&:last-child': { borderBottom: 'none' },
      '&:hover': { background: theme.colors.action.hover },
    }),
    body: css({ display: 'flex', flexDirection: 'column', gap: 2, flex: 1, minWidth: 0 }),
    title: css({ fontSize: theme.typography.base.fontSize, color: theme.colors.text.primary }),
    meta: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
    when: css({
      fontSize: theme.typography.sm.fontSize,
      color: theme.colors.text.secondary,
      whiteSpace: 'nowrap',
    }),
    footer: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1.5), marginTop: theme.spacing(1) }),
  };
}

interface Row {
  id: string;
  type: LifecycleType;
  deviceId: string;
  deviceName: string;
  at: number;
  detail: string;
}

function detailFor(event: DeviceEventLike): string {
  const data = event.data ?? {};

  for (const key of ['message', 'reason', 'detail', 'phone_model', 'model']) {
    const value = data[key];
    if (typeof value === 'string' && value.trim() !== '') return value;
  }

  return '';
}

function toRow(event: DeviceEventLike, names: Map<string, string>): Row | null {
  const type = String(event.type ?? '').toUpperCase();
  if (!isLifecycleType(type)) return null;

  const deviceId = String(event.device_id ?? '');

  return {
    id: String(event.id ?? `${type}-${deviceId}-${event.timestamp ?? event.created_at ?? 0}`),
    type,
    deviceId,
    deviceName: names.get(deviceId) ?? deviceId,
    at: Number(event.timestamp ?? event.created_at ?? 0),
    detail: detailFor(event),
  };
}

export function DeviceNotificationsPage() {
  const styles = useStyles2(getStyles);
  const [filter, setFilter] = useState<LifecycleType | 'all'>('all');
  const [limit, setLimit] = useState(50);

  const online = useEventsByType('DEVICE_ONLINE', { limit });
  const offline = useEventsByType('DEVICE_OFFLINE', { limit });
  const registrationRequest = useEventsByType('REGISTRATION_REQUEST', { limit });
  const registered = useEventsByType('REGISTRATION', { limit });
  const deregistered = useEventsByType('DEREGISTRATION', { limit });
  const recent = useRecentEvents(limit);

  const notifications = useDeviceNotificationHistory({ limit });
  const devices = useDevices();

  const names = useMemo(() => {
    const map = new Map<string, string>();
    const list = (devices.data as { devices?: Array<Record<string, unknown>> } | undefined)?.devices ?? [];

    for (const device of list) {
      const id = String(device.imei ?? device.id ?? '');
      if (id) map.set(id, String(device.name ?? device.imei ?? id));
    }

    return map;
  }, [devices.data]);

  const perType = useMemo(
    () => [online.data, offline.data, registered.data, deregistered.data, registrationRequest.data],
    [online.data, offline.data, registered.data, deregistered.data, registrationRequest.data],
  );

  const rows = useMemo(() => {
    const seen = new Set<string>();
    const out: Row[] = [];

    const delivered = (notifications.data as { entries?: Array<Record<string, unknown>> } | undefined)?.entries ?? [];
    for (const entry of delivered) {
      const type = String(entry.eventType ?? '').toUpperCase();
      if (!isLifecycleType(type)) continue;

      const deviceId = String(entry.deviceId ?? '');
      const id = String(entry.id ?? `${type}-${deviceId}`);

      if (seen.has(id)) continue;
      seen.add(id);

      out.push({
        id,
        type,
        deviceId,
        deviceName: names.get(deviceId) ?? deviceId,
        at: Number(entry.sentAt ?? 0),
        detail: String(entry.channel ? `via ${entry.channel}` : ''),
      });
    }

    for (const data of [...perType, recent.data]) {
      for (const event of eventsOf(data)) {
        const row = toRow(event, names);
        if (row && !seen.has(row.id)) {
          seen.add(row.id);
          out.push(row);
        }
      }
    }

    return out.sort((a, b) => b.at - a.at);
  }, [perType, recent.data, notifications.data, names]);

  const lifecycleQueries = [online, offline, registered, deregistered, registrationRequest];
  const isLoading = lifecycleQueries.some((q) => q.isPending);
  const isError = lifecycleQueries.every((q) => q.isError);

  const visible = filter === 'all' ? rows : rows.filter((row) => row.type === filter);

  if (isLoading) return <LoadingPlaceholder text="Loading device notifications…" />;
  if (isError) {
    const failure = lifecycleQueries.find((q) => q.error)?.error;
    return <ApiErrorSurface title="Could not load device notifications" error={failure} />;
  }

  return (
    <div className={styles.wrap}>
      <div className={styles.tabs} role="group" aria-label="Filter by event">
        <button type="button" className={styles.tab} aria-pressed={filter === 'all'} onClick={() => setFilter('all')}>
          All
          <Tag name={String(rows.length)} />
        </button>
        {LIFECYCLE_TYPES.map((type) => (
          <button
            key={type}
            type="button"
            className={styles.tab}
            aria-pressed={filter === type}
            onClick={() => setFilter(type)}
          >
            <Icon name={TYPE_META[type].icon} size="xs" />
            {TYPE_META[type].label}
            <Tag name={String(rows.filter((row) => row.type === type).length)} />
          </button>
        ))}
      </div>

      {visible.length === 0 ? (

        rows.length === 0 ? (
          <NotificationEmpty
            variant="devices"
            title="No device notifications yet"
            detail="When a device asks to register, comes online, goes offline or is deregistered, it appears here — whatever channel it was delivered on."
          />
        ) : (
          <NotificationEmpty
            variant="filtered"
            title="No notifications of that kind"
            detail="There are device notifications in this window, but none of the kind you picked. Choose All to see them."
          />
        )
      ) : (
        <div className={styles.list}>
          {visible.map((row) => {
            const meta = TYPE_META[row.type];

            return (
              <Link key={row.id} to="/devices" className={styles.row}>
                <Icon name={meta.icon} size="lg" />
                <span className={styles.body}>
                  <span className={styles.title}>
                    {row.deviceName} {meta.label.toLowerCase()}
                  </span>
                  <span className={styles.meta}>{row.detail || row.deviceId}</span>
                </span>
                <span className={styles.when}>{formatTimestamp(row.at, { relative: true })}</span>
                <Icon name="chevron-right" size="sm" />
              </Link>
            );
          })}
        </div>
      )}

      {rows.length > 0 && visible.length > 0 ? (
        <div className={styles.footer}>
          <Button variant="secondary" size="sm" icon="refresh-cw" onClick={() => setLimit((n) => n + 50)}>
            Load 50 more
          </Button>
          {limit > 50 ? (
            <Button variant="secondary" size="sm" fill="text" onClick={() => setLimit(50)}>
              Reset
            </Button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
