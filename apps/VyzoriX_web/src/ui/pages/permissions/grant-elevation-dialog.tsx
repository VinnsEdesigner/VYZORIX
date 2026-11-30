import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { Button, Combobox, Field, Input, Modal, Text } from '@vyzorix/ui';
import { useCurrentUser } from '@/hooks/_shared';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useVyzorTranslation } from '@/hooks/i18n';
import {
  actionLabelKey,
  canManageRole,
  isSelf,
  useGrantElevation,
  type OrganizationMember,
} from '@/hooks/permissions';
import { describeError } from '@/lib/error';
import { notifySuccess } from '@/stores/toast-store';

const TTL_OPTIONS = [
  { value: '15', label: '15 minutes' },
  { value: '30', label: '30 minutes' },
  { value: '60', label: '1 hour' },
  { value: '240', label: '4 hours' },
  { value: '1440', label: '24 hours' },
];

interface GrantableAction {
  action: string;
  scope: string;
  label: string;
}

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
  const { t } = useVyzorTranslation();
  const capabilities = useCapabilities();
  const currentUser = useCurrentUser();
  const { grant, isPending, error, reset } = useGrantElevation(organizationId);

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

  // Only actions the actor actually holds, on an org or device scope. The server
  // re-checks this; the list keeps the dialog from offering a grant it would refuse.
  const grantable = useMemo<GrantableAction[]>(() => {
    const byAction = new Map<string, string>();
    for (const grantString of capabilities.grants) {
      const separator = grantString.indexOf(':');
      if (separator < 0) continue;
      const action = grantString.slice(0, separator);
      const scope = grantString.slice(separator + 1);
      if (!scope.startsWith('devices:') && !scope.startsWith('org:')) continue;
      if (!byAction.has(action)) byAction.set(action, scope);
    }

    return [...byAction.entries()]
      .map(([action, scope]) => ({
        action,
        scope,
        label: t(actionLabelKey(action), { defaultValue: action }),
      }))
      .sort((a, b) => a.label.localeCompare(b.label));
  }, [capabilities.grants, t]);

  const initialMember = manageable.some((member) => member.user_id === initialUserId)
    ? initialUserId
    : manageable[0]?.user_id;
  const [userId, setUserId] = useState(initialMember ?? '');
  const [action, setAction] = useState(grantable[0]?.action ?? '');
  const selectedAction = grantable.find((candidate) => candidate.action === action);
  const [scope, setScope] = useState(selectedAction?.scope ?? '');
  const [ttl, setTtl] = useState('30');
  const [reason, setReason] = useState('');

  const chooseAction = (next: string | null) => {
    const value = next ?? '';
    setAction(value);
    setScope(grantable.find((candidate) => candidate.action === value)?.scope ?? '');
  };

  const scopeLocked = selectedAction?.scope.startsWith('org:') ?? false;
  const member = manageable.find((candidate) => candidate.user_id === userId);
  const memberLabel = member ? member.user_name || member.user_email || member.user_id : '';

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!userId || !action || !scope) return;

    try {
      await grant({ userId, action, scope, ttlMinutes: Number(ttl), reason });
      notifySuccess(t('permissions.elevations.granted', { defaultValue: 'Temporary access granted' }), memberLabel);
      onDismiss();
    } catch {
      // the mutation error is rendered inline
    }
  };

  return (
    <Modal
      title={t('permissions.elevations.dialog.title', { defaultValue: 'Grant temporary access' })}
      isOpen
      onDismiss={onDismiss}
      hideCloseButton
    >
      <form onSubmit={submit} className={formStyle}>
        {manageable.length === 0 ? (
          <Text color="secondary">
            {t('permissions.elevations.dialog.noMembers', {
              defaultValue: 'You have no members you can grant access to.',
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
              label={t('permissions.elevations.action', { defaultValue: 'Permission' })}
              description={t('permissions.elevations.actionHint', {
                defaultValue: 'You can only lend a permission you hold.',
              })}
            >
              <Combobox
                aria-label={t('permissions.elevations.action', { defaultValue: 'Permission' })}
                value={action}
                options={grantable.map((candidate) => ({ value: candidate.action, label: candidate.label }))}
                onChange={chooseAction}
                isClearable={false}
              />
            </Field>
            <Field
              label={t('permissions.elevations.scope', { defaultValue: 'Scope' })}
              description={t('permissions.elevations.scopeHint', {
                defaultValue: 'Use devices:* for every device, or devices:<imei> for one.',
              })}
            >
              <Input value={scope} onChange={(event) => setScope(event.target.value)} disabled={scopeLocked} />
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
          </>
        )}
        {error ? <p className={errorStyle}>{describeError(error)}</p> : null}
        <div className={actionsStyle}>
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
            disabled={manageable.length === 0 || grantable.length === 0 || !action || !scope}
          >
            {t('permissions.elevations.dialog.submit', { defaultValue: 'Grant' })}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

const formStyle = css({ display: 'flex', flexDirection: 'column', gap: 16 });
const actionsStyle = css({ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 8 });
const errorStyle = css({ margin: 0, fontSize: 13, color: '#f87171' });
