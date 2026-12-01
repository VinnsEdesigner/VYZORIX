import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, Combobox, Field, Modal } from '@vyzorix/ui';
import { assignableRoles, roleLabelKey } from '@/hooks/permissions';
import { useUpdateMemberRole } from '@/hooks/organization';
import { useInvalidateOrgAccess } from '@/hooks/permissions';
import { useVyzorTranslation } from '@/hooks/i18n';
import { notifyError, notifySuccess } from '@/stores/toast-store';

export interface ChangeRoleDialogProps {
  organizationId: string;
  memberId: string;
  memberLabel: string;
  currentRole: string;
  actorRole: string | undefined;
  onDismiss: () => void;
}

export function ChangeRoleDialog({
  organizationId,
  memberId,
  memberLabel,
  currentRole,
  actorRole,
  onDismiss,
}: ChangeRoleDialogProps) {
  const { t } = useVyzorTranslation();
  const updateRole = useUpdateMemberRole();
  const invalidate = useInvalidateOrgAccess();
  const roles = assignableRoles(actorRole);
  const [role, setRole] = useState(roles.includes(currentRole) ? currentRole : (roles[roles.length - 1] ?? ''));

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!role) return;
    updateRole.mutate(
      { id: organizationId, memberId, data: { role } },
      {
        onSuccess: () => {
          notifySuccess(t('permissions.roleUpdated', { defaultValue: 'Role updated' }), memberLabel);
          void invalidate();
          onDismiss();
        },
        onError: () => notifyError(t('permissions.roleUpdateFailed', { defaultValue: 'Could not change role' }), memberLabel),
      },
    );
  };

  return (
    <Modal title={t('permissions.changeRole.title', { defaultValue: 'Change role' })} isOpen onDismiss={onDismiss} hideCloseButton>
      <form onSubmit={submit} className={formStyle}>
        <Field
          label={t('permissions.changeRole.member', { defaultValue: 'Member' })}
          description={t('permissions.changeRole.hint', {
            defaultValue: 'The new role takes effect immediately.',
          })}
        >
          <div className={memberStyle}>{memberLabel}</div>
        </Field>
        <Field label={t('permissions.changeRole.role', { defaultValue: 'New role' })}>
          <Combobox
            aria-label={t('permissions.changeRole.role', { defaultValue: 'New role' })}
            value={role}
            options={roles.map((value) => ({
              value,
              label: t(roleLabelKey(value), { defaultValue: value.replace('_', ' ') }),
            }))}
            onChange={(next) => setRole(next ?? '')}
            isClearable={false}
          />
        </Field>
        <div className={actionsStyle}>
          <Button type="button" variant="secondary" onClick={onDismiss}>
            {t('cancel', { defaultValue: 'Cancel' })}
          </Button>
          <Button type="submit" variant="primary" loading={updateRole.isPending} disabled={!role}>
            {t('permissions.changeRole.submit', { defaultValue: 'Change role' })}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

const formStyle = css({ display: 'flex', flexDirection: 'column', gap: 16 });
const memberStyle = css({ color: 'inherit' });
const actionsStyle = css({ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 8 });
