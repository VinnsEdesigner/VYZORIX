import { scopeLabelKey } from '@/hooks/permissions';

type Translate = (key: string, options?: { defaultValue?: string }) => string;

const DEVICE_FAMILY = 'devices';

function capitalise(value: string): string {
  return value.charAt(0).toUpperCase() + value.slice(1);
}

export function scopeDisplayLabel(scope: string | null | undefined, t: Translate): string {
  if (!scope) return '—';

  const [family = '', ...rest] = scope.split(':');
  if (family === DEVICE_FAMILY) {
    const isWildcard = rest.length === 1 && rest[0] === '*';

    return isWildcard
      ? t(scopeLabelKey(DEVICE_FAMILY), { defaultValue: 'Devices' })
      : t('permissions.scope.oneDevice', { defaultValue: 'One device' });
  }

  return t(scopeLabelKey(family), { defaultValue: capitalise(family) });
}
