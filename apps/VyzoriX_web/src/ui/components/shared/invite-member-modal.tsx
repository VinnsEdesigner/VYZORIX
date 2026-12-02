import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, Combobox, Field, Input, Modal } from '@vyzorix/ui';
import { useInviteMember } from '@/hooks/organization';
import { useVyzorTranslation } from '@/hooks/i18n';
import { notifyError, notifySuccess } from '@/stores/toast-store';

export interface InviteMemberModalProps {
  organizationId: string;
  onDismiss: () => void;
}

const ROLE_OPTIONS = [
  { value: 'operator', label: 'Operator' },
  { value: 'viewer', label: 'Viewer' },
  { value: 'admin', label: 'Administrator' },
];

export function InviteMemberModal({ organizationId, onDismiss }: InviteMemberModalProps) {
  const invite = useInviteMember();
  const { t } = useVyzorTranslation();
  const [email, setEmail] = useState('');
  const [role, setRole] = useState('operator');
  const [notes, setNotes] = useState('');

  const close = () => {
    setEmail('');
    setRole('operator');
    setNotes('');
    onDismiss();
  };

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!notes.trim()) return;

    invite.mutate(
      { data: { organizationId, email, role, notes: notes.trim() } },
      {
        onSuccess: () => {
          notifySuccess(t('permissions.invite.sent', { defaultValue: 'Invitation sent' }), email);
          close();
        },
        onError: () => notifyError(t('permissions.invite.failed', { defaultValue: 'Could not send invitation' }), email),
      },
    );
  };

  return (
    <Modal title={t('permissions.invite.title', { defaultValue: 'Invite member' })} isOpen onDismiss={close} hideCloseButton>
      <form onSubmit={submit} className={formStyle}>
        <Field label={t('permissions.invite.email', { defaultValue: 'Email' })} required description={t('permissions.invite.emailHint', { defaultValue: 'They join this organisation only after accepting.' })}>
          <Input type="email" value={email} onChange={(event) => setEmail(event.target.value)} required autoFocus />
        </Field>
        <Field label={t('permissions.invite.role', { defaultValue: 'Role' })}>
          <Combobox
            aria-label={t('permissions.invite.role', { defaultValue: 'Role' })}
            value={role}
            options={ROLE_OPTIONS}
            onChange={(next) => setRole(next ?? 'operator')}
            isClearable={false}
          />
        </Field>
        <Field
          label={t('permissions.invite.notes', { defaultValue: 'Notes' })}
          required
          description={t('permissions.invite.notesHint', {
            defaultValue: 'Shared with the invitee. This is required.',
          })}
        >
          <Input
            value={notes}
            onChange={(event) => setNotes(event.target.value)}
            placeholder={t('permissions.invite.notesPlaceholder', {
              defaultValue: 'Why are you inviting them?',
            })}
            required
            maxLength={500}
          />
        </Field>
        <div className={formActionsStyle}>
          <Button type="button" variant="secondary" onClick={close}>
            {t('cancel', { defaultValue: 'Cancel' })}
          </Button>
          <Button
            type="submit"
            variant="primary"
            loading={invite.isPending}
            disabled={!email.trim() || !notes.trim()}
          >
            {t('permissions.invite.submit', { defaultValue: 'Send invitation' })}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

const formStyle = css({ display: 'flex', flexDirection: 'column', gap: 16 });
const formActionsStyle = css({ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 8 });
