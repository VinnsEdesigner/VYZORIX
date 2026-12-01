import { useState } from 'react';
import { css } from '@emotion/css';
import { Link, useNavigate } from '@tanstack/react-router';
import { Alert, Button, Icon, Text, useStyles2, type IconName, type VyzorixTheme } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useCurrentOrganizationId } from '@/hooks/_shared';
import { useReinstateMember, useRemoveMember, useSuspendMember } from '@/hooks/organization';
import { notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';

export type MemberActionKey = 'suspend' | 'reinstate' | 'remove';

interface ActionDef {
  key: MemberActionKey;
  icon: IconName;
  title: string;
  summary: string;
  destructive?: boolean;
}

function getStyles(theme: VyzorixTheme) {
  return {
    panel: css({
      display: 'flex',
      flexDirection: 'column',
      padding: theme.spacing(2.5),
      background: theme.colors.background.primary,
      borderRadius: theme.shape.radius.lg,
    }),
    panelTitle: css({
      margin: 0,
      marginBottom: theme.spacing(2),
      fontSize: theme.typography.h6.fontSize,
      fontWeight: theme.typography.fontWeightMedium,
    }),
    rows: css({ display: 'flex', flexDirection: 'column' }),
    row: css({
      display: 'flex',
      alignItems: 'center',
      gap: theme.spacing(1.5),
      padding: theme.spacing(1.75, 1.5),
      borderRadius: theme.shape.radius.default,
      textDecoration: 'none',
      color: 'inherit',
      '&:hover': { background: theme.colors.action.hover },
      '&:focus-visible': { outline: `2px solid ${theme.colors.primary.main}`, outlineOffset: -2 },
    }),
    info: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.25), flex: 1, minWidth: 0 }),
    summary: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, lineHeight: 1.5 }),
    chevron: css({ flexShrink: 0, color: theme.colors.text.disabled, display: 'inline-flex' }),
    section: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
    intro: css({ margin: 0, color: theme.colors.text.secondary, lineHeight: 1.6 }),
    actions: css({ display: 'flex', gap: theme.spacing(1), marginTop: theme.spacing(1) }),
  };
}

export function memberActions(status: string): ActionDef[] {
  const actions: ActionDef[] = [];

  if (status === 'suspended') {
    actions.push({
      key: 'reinstate',
      icon: 'play',
      title: 'Reinstate this member',
      summary: 'Restores their access to this organisation. They are told, with the reason you give.',
    });
  } else {
    actions.push({
      key: 'suspend',

      icon: 'lock',
      title: 'Suspend this member',
      summary: 'Pauses their access without ending their membership. They are told, with the reason you give.',
    });
  }

  actions.push({
    key: 'remove',
    icon: 'trash',
    title: 'Remove from the organisation',
    summary: 'Ends the membership. Their account is not deleted. They are told, with the reason you give.',
    destructive: true,
  });

  return actions;
}

export function memberActionByKey(key: string): ActionDef | undefined {

  return memberActions('active').find((a) => a.key === key) ?? memberActions('suspended').find((a) => a.key === key);
}

export interface MemberActionsPanelProps {
  userId: string;
  status: string;
}

export function MemberActionsPanel({ userId, status }: MemberActionsPanelProps) {
  const styles = useStyles2(getStyles);
  const actions = memberActions(status);

  return (
    <div className={styles.rows}>
      {actions.map((action) => (
        <Link
          key={action.key}
          to="/admin/users/$userId/actions/$action"
          params={{ userId, action: action.key }}
          className={styles.row}
        >
          <Icon name={action.icon} size="lg" />
          <span className={styles.info}>
            <Text weight="medium">{action.title}</Text>
            <span className={styles.summary}>{action.summary}</span>
          </span>
          <span className={styles.chevron}>
            <Icon name="chevron-right" size="lg" />
          </span>
        </Link>
      ))}
    </div>
  );
}

export interface MemberActionPageProps {
  userId: string;
  memberId: string;
  action: string;
  status: string;
  memberLabel: string;
}

export function MemberActionPage({ userId, memberId, action, status, memberLabel }: MemberActionPageProps) {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const organizationId = useCurrentOrganizationId();
  const capabilities = useCapabilities();

  const suspend = useSuspendMember();
  const reinstate = useReinstateMember();
  const remove = useRemoveMember();

  const [reason, setReason] = useState('');
  const [error, setError] = useState<string | null>(null);

  const def = memberActionByKey(action);
  if (!def) {
    return (
      <Alert severity="error" title="Unknown action">
        That action does not exist.
      </Alert>
    );
  }

  const canAct = capabilities.can('members.write');
  const trimmed = reason.trim();
  const busy = suspend.isPending || reinstate.isPending || remove.isPending;

  // userId, not memberId: the detail route keys on the account id, and the membership
  // id would make it look up a person who does not exist ("not a member").
  const goBack = () => void navigate({ to: '/admin/users/$userId', params: { userId } as never });

  const run = async () => {
    if (!organizationId) return;
    setError(null);

    if (trimmed.length === 0) {
      setError('Give a reason. The member is told why, so this cannot be empty.');

      return;
    }

    const payload = { id: organizationId, memberId, data: { reason: trimmed } };

    try {
      if (action === 'suspend') {
        await suspend.mutateAsync(payload);
        notifySuccess('Member suspended', 'They have been told, with your reason.');
      } else if (action === 'reinstate') {
        await reinstate.mutateAsync(payload);
        notifySuccess('Member reinstated', 'They have been told, with your reason.');
      } else {
        await remove.mutateAsync(payload);
        notifySuccess('Member removed from the organisation', 'They have been told, with your reason.');
        void navigate({ to: '/admin/users' });

        return;
      }

      goBack();
    } catch (err) {
      setError(describeError(err));
    }
  };

  return (
    <section className={styles.panel}>
      <h3 className={styles.panelTitle}>{def.title}</h3>
      <div className={styles.section}>
        <p className={styles.intro}>
          This applies to {memberLabel}. They will be notified for this action, and your reason is shared
          with them — so write it for them to read.
        </p>

        {status === 'suspended' && action === 'suspend' ? (
          <Alert severity="info" title="Already suspended">
            This member is already suspended.
          </Alert>
        ) : null}

        {!canAct ? (
          <Alert severity="warning" title="Read only">
            Changing a member requires the members.write permission.
          </Alert>
        ) : null}

        <label className={css({ display: 'flex', flexDirection: 'column', gap: 6 })}>
          <span className={css({ fontSize: 13, fontWeight: 500 })}>Reason (shown to the member)</span>
          <textarea
            value={reason}
            onChange={(event) => setReason(event.target.value)}
            rows={5}
            maxLength={500}
            disabled={!canAct || busy}
            placeholder={
              action === 'remove'
                ? 'For example: their contract ended and their access is no longer required.'
                : 'For example: investigating unusual device activity from this account.'
            }
            className={css({
              width: '100%',
              resize: 'vertical',
              fontFamily: 'inherit',
              fontSize: 14,
              lineHeight: 1.6,
              padding: 10,
              borderRadius: 6,
            })}
          />
          <span className={css({ fontSize: 12, opacity: 0.7 })}>{trimmed.length}/500</span>
        </label>

        {error ? (
          <Alert severity="error" title="Could not complete the action">
            {error}
          </Alert>
        ) : null}

        <div className={styles.actions}>
          <Button
            variant={def.destructive ? 'destructive' : 'primary'}
            loading={busy}
            disabled={!canAct || trimmed.length === 0}
            onClick={() => void run()}
          >
            {def.title}
          </Button>
          <Button variant="secondary" fill="text" onClick={goBack}>
            Cancel
          </Button>
        </div>
      </div>
    </section>
  );
}
