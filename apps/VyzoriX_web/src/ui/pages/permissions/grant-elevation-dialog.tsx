import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import {
  Button,
  Checkbox,
  Combobox,
  Field,
  Input,
  LoadingPlaceholder,
  Modal,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCurrentUser } from '@/hooks/_shared';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useDevices } from '@/hooks/device';
import { useVyzorTranslation } from '@/hooks/i18n';
import {
  actionSetLabelKey,
  canManageRole,
  isSelf,
  useGrantablePermissions,
  useGrantElevation,
  type OrganizationMember,
} from '@/hooks/permissions';
import { describeError } from '@/lib/error';
import { notifySuccess } from '@/stores/toast-store';
import { scopeDisplayLabel } from './permission-scope';

const TTL_OPTIONS = [
  { value: '15', label: '15 minutes' },
  { value: '30', label: '30 minutes' },
  { value: '60', label: '1 hour' },
  { value: '240', label: '4 hours' },
  { value: '1440', label: '24 hours' },
];

export interface GrantElevationDialogProps {
  organizationId: string;
  members: OrganizationMember[];
  initialUserId?: string;
  onDismiss: () => void;
}

export function GrantElevationDialog({
  organizationId,
  members,
  initialUserId,
  onDismiss,
}: GrantElevationDialogProps) {
  const styles = useStyles2(getStyles);
  const { t } = useVyzorTranslation();
  const capabilities = useCapabilities();
  const currentUser = useCurrentUser();
  const { grant, isPending, error, reset } = useGrantElevation(organizationId);
  const grantable = useGrantablePermissions(organizationId, currentUser.id);
  const devicesQuery = useDevices({ limit: 100 });

  const manageable = useMemo(
    () =>
      members.filter(
        (member) =>
          member.status === 'active' &&
          canManageRole(capabilities.myRole, member.role) &&
          !isSelf(currentUser.id, member.user_id),
      ),
    [members, capabilities.myRole, currentUser.id],
  );

  const resourceGroups = useMemo(() => {
    const groups = new Map<string, typeof grantable.permissions>();
    for (const permission of grantable.permissions) {
      const resource = resourceOf(permission.action);
      const list = groups.get(resource) ?? [];
      list.push(permission);
      groups.set(resource, list);
    }
    return groups;
  }, [grantable.permissions]);

  const resourceOptions = useMemo(
    () =>
      [...resourceGroups.keys()]
        .sort()
        .map((resource) => ({
          value: resource,
          label: t(actionSetLabelKey(resource), { defaultValue: resource }),
        })),
    [resourceGroups, t],
  );

  const [resource, setResource] = useState('');
  const [level, setLevel] = useState('');
  const [scope, setScope] = useState('');
  const [ttl, setTtl] = useState('30');
  const [reason, setReason] = useState('');
  const [delegable, setDelegable] = useState(false);

  const activeResource = resource || resourceOptions[0]?.value || '';
  const grantsForResource = resourceGroups.get(activeResource) ?? [];
  const levelOptions = grantsForResource.map((permission) => ({
    value: levelOf(permission.action),
    label: t(`permissions.level.${levelOf(permission.action)}`, { defaultValue: levelOf(permission.action) }),
  }));
  const activeLevel = level || levelOptions[0]?.value || '';
  const selected = grantsForResource.find((permission) => levelOf(permission.action) === activeLevel) ?? grantsForResource[0];
  const scopeFamily = selected?.scope.split(':')[0] ?? '';
  const deviceScope = selected?.scope.startsWith('devices:') && selected?.source !== 'delegation';
  const effectiveScope = deviceScope
    ? scope.startsWith('devices:')
      ? scope
      : 'devices:*'
    : (selected?.scope ?? '');
  const canDelegate = capabilities.myRole === 'super_admin' && selected?.source !== 'delegation';

  const deviceOptions = [
    { value: 'devices:*', label: t('permissions.elevations.allDevices', { defaultValue: 'All devices' }) },
    ...(devicesQuery.data?.devices ?? [])
      .filter((device) => Boolean(device.imei))
      .map((device) => ({
        value: `devices:${device.imei}`,
        label: device.device_name ? `${device.device_name} (${device.imei})` : (device.imei ?? ''),
      })),
  ];

  const scopeHint =
    selected?.source === 'delegation'
      ? t('permissions.elevations.scopeDelegated', { defaultValue: 'Delegated grants keep the same scope.' })
      : scopeFamily === 'org'
        ? t('permissions.elevations.scopeOrg', { defaultValue: 'Applies to the whole organisation.' })
        : scopeFamily === 'devices'
          ? t('permissions.elevations.scopeDevices', { defaultValue: 'All devices, or one device.' })
          : t('permissions.elevations.scopeFamily', {
              defaultValue: 'Applies to all {{family}} in the organisation.',
              family: scopeFamily,
            });

  const initialMember = manageable.some((member) => member.user_id === initialUserId)
    ? initialUserId
    : manageable[0]?.user_id;
  const [userId, setUserId] = useState(initialMember ?? '');

  const chooseResource = (next: string | null) => {
    setResource(next ?? '');
    setLevel('');
    setScope('');
  };

  const chooseLevel = (next: string | null) => {
    setLevel(next ?? '');
    setScope('');
  };

  const member = manageable.find((candidate) => candidate.user_id === userId);
  const memberLabel = member ? member.user_name || member.user_email || member.user_id : '';

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!userId || !selected) return;

    try {
      await grant({
        userId,
        action: selected.action,
        scope: effectiveScope,
        ttlMinutes: Number(ttl),
        reason,
        delegable: canDelegate && delegable,
      });
    } catch {
      return;
    }

    notifySuccess(t('permissions.elevations.granted', { defaultValue: 'Temporary access granted' }), memberLabel);
    onDismiss();
  };

  return (
    <Modal
      title={t('permissions.elevations.dialog.title', { defaultValue: 'Grant temporary access' })}
      isOpen
      onDismiss={onDismiss}
      hideCloseButton
    >
      <form onSubmit={submit} className={styles.form}>
        {grantable.isLoading ? (
          <LoadingPlaceholder text={t('permissions.grantable.loading', { defaultValue: 'Loading permissions…' })} />
        ) : manageable.length === 0 ? (
          <Text color="secondary">
            {t('permissions.elevations.dialog.noMembers', {
              defaultValue: 'You have no members you can grant access to.',
            })}
          </Text>
        ) : resourceOptions.length === 0 ? (
          <Text color="secondary">
            {t('permissions.elevations.dialog.noPermissions', {
              defaultValue: 'You have no permissions you can grant.',
            })}
          </Text>
        ) : (
          <>
            <Field label={t('permissions.elevations.member', { defaultValue: 'Member' })}>
              <Combobox
                aria-label={t('permissions.elevations.member', { defaultValue: 'Member' })}
                value={userId}
                options={manageable.map((candidate) => ({
                  value: candidate.user_id ?? '',
                  label: candidate.user_name || candidate.user_email || candidate.user_id || '',
                }))}
                onChange={(next) => setUserId(next ?? '')}
                isClearable={false}
              />
            </Field>
            <Field
              label={t('permissions.elevations.resource', { defaultValue: 'Resource' })}
              description={t('permissions.elevations.actionHint', {
                defaultValue: 'You can only lend a permission you hold or one that was delegated to you.',
              })}
            >
              <Combobox
                aria-label={t('permissions.elevations.resource', { defaultValue: 'Resource' })}
                value={activeResource}
                options={resourceOptions}
                onChange={chooseResource}
                isClearable={false}
              />
            </Field>
            <Field label={t('permissions.elevations.level', { defaultValue: 'Level' })}>
              <Combobox
                aria-label={t('permissions.elevations.level', { defaultValue: 'Level' })}
                value={activeLevel}
                options={levelOptions}
                onChange={chooseLevel}
                isClearable={false}
              />
            </Field>
            <Field
              label={t('permissions.elevations.scope', { defaultValue: 'Scope' })}
              description={scopeHint}
            >
              {deviceScope ? (
                <Combobox
                  aria-label={t('permissions.elevations.scope', { defaultValue: 'Scope' })}
                  value={effectiveScope}
                  options={deviceOptions}
                  onChange={(next) => setScope(next ?? 'devices:*')}
                  isClearable={false}
                />
              ) : (
                <div className={styles.scopeValue}>{scopeDisplayLabel(selected?.scope, t)}</div>
              )}
            </Field>
            <Field label={t('permissions.elevations.duration', { defaultValue: 'Duration' })}>
              <Combobox
                aria-label={t('permissions.elevations.duration', { defaultValue: 'Duration' })}
                value={ttl}
                options={TTL_OPTIONS}
                onChange={(next) => setTtl(next ?? '30')}
                isClearable={false}
              />
            </Field>
            <Field label={t('permissions.elevations.reason', { defaultValue: 'Reason' })}>
              <Input
                value={reason}
                onChange={(event) => setReason(event.target.value)}
                placeholder={t('permissions.elevations.reasonPlaceholder', {
                  defaultValue: 'Why does this member need it?',
                })}
              />
            </Field>
            {canDelegate ? (
              <Checkbox
                checked={delegable}
                onChange={(event) => setDelegable(event.target.checked)}
                label={t('permissions.elevations.allowDelegation', {
                  defaultValue: 'Allow this member to grant it to others',
                })}
              />
            ) : null}
          </>
        )}
        {error ? <p className={styles.error}>{describeError(error)}</p> : null}
        <div className={styles.actions}>
          <Button
            type="button"
            variant="secondary"
            onClick={() => {
              reset();
              onDismiss();
            }}
          >
            {t('cancel', { defaultValue: 'Cancel' })}
          </Button>
          <Button
            type="submit"
            variant="primary"
            loading={isPending}
            disabled={manageable.length === 0 || resourceOptions.length === 0 || !selected || !userId}
          >
            {t('permissions.elevations.dialog.submit', { defaultValue: 'Grant' })}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function resourceOf(action: string): string {
  const index = action.lastIndexOf('.');
  return index > 0 ? action.slice(0, index) : action;
}

function levelOf(action: string): string {
  const index = action.lastIndexOf('.');
  return index > 0 ? action.slice(index + 1) : 'read';
}

const getStyles = (theme: VyzorixTheme) => ({
  form: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1), marginTop: theme.spacing(1) }),
  error: css({ margin: 0, fontSize: theme.typography.sm.fontSize, color: theme.colors.error.text }),
  scopeValue: css({
    display: 'flex',
    alignItems: 'center',
    minHeight: 32,
    padding: `0 ${theme.spacing(1.5)}`,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace',
  }),
});
