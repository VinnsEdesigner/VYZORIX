import { useState } from 'react';
import { Button, Field, Input, Modal } from '@vyzorix/ui';
import { useInviteMember } from '@/hooks/organization';

export interface InviteMemberModalProps {
  organizationId: string;
  onDismiss: () => void;
}

// Invite a new member by email + role. The server enforces the org's domain and
// membership caps; this dialog only collects the request.
export function InviteMemberModal({ organizationId, onDismiss }: InviteMemberModalProps) {
  const invite = useInviteMember();
  const [email, setEmail] = useState('');
  const [role, setRole] = useState('viewer');

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    invite.mutate(
      { data: { organization_id: organizationId, email, role } as never },
      { onSuccess: onDismiss },
    );
  };

  return (
    <Modal title="Invite member" isOpen onDismiss={onDismiss} hideCloseButton>
      <form onSubmit={submit}>
        <Field label="Email">
          <Input type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
        </Field>
        <Field label="Role">
          <Input value={role} onChange={(e) => setRole(e.target.value)} />
        </Field>
        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 8 }}>
          <Button type="button" variant="secondary" onClick={onDismiss}>Cancel</Button>
          <Button type="submit" variant="primary" loading={invite.isPending} disabled={!email}>Invite</Button>
        </div>
      </form>
    </Modal>
  );
}
