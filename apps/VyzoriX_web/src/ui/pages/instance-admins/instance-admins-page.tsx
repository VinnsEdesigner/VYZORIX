import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { Badge, Button, Icon, LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { EmptySurface, StatusSurface } from '@/ui/components/shared/surface-state';
import { describeError } from '@/lib/error';
import { useCapabilities, useCurrentUser } from '@/hooks/_shared';
import {
  INSTANCE_ROLE_ADMIN,
  INSTANCE_ROLE_NONE,
  INSTANCE_ROLE_VIEWER,
  useGrantInstanceRole,
  useInstanceAdmins,
  useLookupInstanceUser,
  useSetInstanceRole,
  type InstanceUserRow,
} from '@/hooks/instance';
import { notifyError, notifySuccess } from '@/stores/toast-store';

const JIT_OPTIONS = [
  { value: 0, label: 'Permanent' },
  { value: 60, label: '1 hour' },
  { value: 240, label: '4 hours' },
  { value: 1440, label: '24 hours' },
];

const ROLE_LABEL: Record<string, string> = {
  [INSTANCE_ROLE_ADMIN]: 'Instance admin',
  [INSTANCE_ROLE_VIEWER]: 'Instance viewer',
};

export function InstanceAdminsPage() {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const me = useCurrentUser();
  const [pending, setPending] = useState<InstanceUserRow | null>(null);

  const admins = useInstanceAdmins(capabilities.hasInstanceAccess);
  const setRole = useSetInstanceRole();
  const grant = useGrantInstanceRole();

  const adminCount = useMemo(() => admins.users.filter((u) => !u.disabled).length, [admins.users]);

  if (!capabilities.hasInstanceAccess) {
    return (
      <Page title="Instance admins" subTitle="Who can administer this deployment">
        <EmptySurface
          illustration="activity"
          title="Instance authority required"
          detail="This page manages deployment-wide administrators. Your account does not hold instance authority, so it is not available."
        />
      </Page>
    );
  }

  const readOnly = !capabilities.isInstanceAdmin;

  const onConfirm = (role: string, ttlMinutes: number) => {
    if (!pending) return;

    const target = pending;
    setPending(null);

    const done = {
      onSuccess: () => {
        void admins.refetch();
        notifySuccess(
          role === INSTANCE_ROLE_NONE ? 'Instance authority revoked' : 'Instance authority granted',
          target.email,
        );
      },
      onError: (error: unknown) => notifyError('Could not change the instance role', describeError(error)),
    };

    if (role === INSTANCE_ROLE_NONE) {
      setRole.mutate({ id: target.id, role }, done);

      return;
    }

    grant.mutate({ user_id: target.id, role, ttl_minutes: ttlMinutes }, done);
  };

  return (
    <Page
      title="Instance admins"
      subTitle="Who can administer this deployment, across every organisation"
      actions={
        <Button
          variant="secondary"
          size="sm"
          icon="refresh-cw"
          onClick={() => void admins.refetch()}
          loading={admins.isFetching}
        >
          Refresh
        </Button>
      }
    >
      <div className={styles.notice}>
        <Icon name="info" size="sm" />
        <span>
          Instance authority is deployment-wide. You cannot change your own role, and the last administrator cannot be
          removed — the server enforces both. An elevation with an expiry lapses on its own.
        </span>
      </div>

      {readOnly ? null : <AddAdminPanel existing={admins.users} onFound={setPending} busy={grant.isPending} />}

      {admins.isPending ? (
        <LoadingPlaceholder text="Reading instance administrators…" />
      ) : admins.isError ? (
        <StatusSurface
          icon="alert-triangle"
          tone="error"
          title="Could not read the instance administrators"
          detail={describeError(admins.error)}
          actions={
            <Button variant="secondary" size="sm" icon="refresh-cw" onClick={() => void admins.refetch()}>
              Try again
            </Button>
          }
        />
      ) : admins.users.length === 0 ? (
        <EmptySurface
          illustration="activity"
          title="No instance administrators"
          detail="No account currently holds instance authority."
        />
      ) : (
        <div className={styles.table}>
          <div className={styles.head}>
            <span>Administrator</span>
            <span>Instance role</span>
            <span className={styles.statusHead}>Status</span>
            <span />
          </div>
          <div className={styles.rows}>
            {admins.users.map((u) => {
              const self = u.id === me?.id;
              const last = adminCount <= 1;
              const blocked = self || last;
              const reason = self
                ? 'You cannot change your own instance role'
                : last
                  ? 'This is the last administrator'
                  : undefined;

              return (
                <div key={u.id} className={styles.row}>
                  <span className={styles.user}>
                    <span className={styles.email}>{u.email}</span>
                    {u.name ? <span className={styles.name}>{u.name}</span> : null}
                  </span>
                  <span className={styles.role}>
                    <Badge
                      color={u.instanceRole === INSTANCE_ROLE_ADMIN ? 'primary' : 'secondary'}
                      text={ROLE_LABEL[u.instanceRole] ?? u.instanceRole}
                    />
                  </span>
                  <span className={styles.statusHead}>
                    <Badge color={u.disabled ? 'error' : 'success'} text={u.disabled ? 'disabled' : 'active'} />
                  </span>
                  <span className={styles.action}>
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={readOnly || blocked || setRole.isPending}
                      title={reason}
                      onClick={() => setPending(u)}
                    >
                      Revoke
                    </Button>
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {pending ? <ConfirmSheet target={pending} onCancel={() => setPending(null)} onConfirm={onConfirm} /> : null}
    </Page>
  );
}

function AddAdminPanel({
  existing,
  onFound,
  busy,
}: {
  existing: InstanceUserRow[];
  onFound: (row: InstanceUserRow) => void;
  busy: boolean;
}) {
  const styles = useStyles2(getStyles);
  const [email, setEmail] = useState('');
  const [name, setName] = useState('');
  const lookup = useLookupInstanceUser(email, name);

  const found = lookup.data;
  const already = found ? existing.some((u) => u.id === found.id) : false;

  return (
    <div className={styles.panel}>
      <h2 className={styles.panelTitle}>Grant authority</h2>
      <p className={styles.panelHint}>
        Enter the person&apos;s email and display name exactly as they appear on their account. The server answers only
        if a verified account matches both.
      </p>

      <div className={styles.panelRow}>
        <input
          className={styles.input}
          type="email"
          placeholder="Email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          aria-label="Account email"
        />
        <input
          className={styles.input}
          type="text"
          placeholder="Display name"
          value={name}
          onChange={(e) => setName(e.target.value)}
          aria-label="Account display name"
        />
        <Button
          variant="primary"
          size="sm"
          disabled={busy || !found || already}
          onClick={() =>
            found &&
            onFound({
              id: found.id ?? '',
              email: found.email ?? '',
              name: found.name ?? '',
              instanceRole: found.instance_role ?? INSTANCE_ROLE_NONE,
              disabled: Boolean(found.disabled),
            })
          }
        >
          {already ? 'Already an administrator' : 'Grant authority'}
        </Button>
      </div>

      {lookup.isError ? (
        <span className={styles.panelError}>

          {describeError(lookup.error)}
        </span>
      ) : null}
    </div>
  );
}

function ConfirmSheet({
  target,
  onCancel,
  onConfirm,
}: {
  target: InstanceUserRow;
  onCancel: () => void;
  onConfirm: (role: string, ttlMinutes: number) => void;
}) {
  const styles = useStyles2(getStyles);
  const granting = target.instanceRole === INSTANCE_ROLE_NONE;
  const [role, setRole] = useState(INSTANCE_ROLE_ADMIN);
  const [ttl, setTtl] = useState(0);

  return (
    <div className={styles.scrim} role="dialog" aria-modal="true" aria-label="Confirm instance role change">
      <div className={styles.sheet}>
        <h2 className={styles.sheetTitle}>{granting ? 'Grant instance authority?' : 'Revoke instance authority?'}</h2>
        <p className={styles.sheetBody}>
          {granting
            ? `${target.email} will be able to act across every organisation in this deployment.`
            : `${target.email} will lose deployment-wide authority and keep their organisation roles.`}
        </p>

        {granting ? (
          <>
            <label className={styles.field}>
              <span className={styles.fieldLabel}>Role</span>
              <select className={styles.select} value={role} onChange={(e) => setRole(e.target.value)}>
                <option value={INSTANCE_ROLE_ADMIN}>Instance admin</option>
                <option value={INSTANCE_ROLE_VIEWER}>Instance viewer (read-only)</option>
              </select>
            </label>
            <label className={styles.field}>
              <span className={styles.fieldLabel}>Duration</span>
              <select className={styles.select} value={ttl} onChange={(e) => setTtl(Number(e.target.value))}>
                {JIT_OPTIONS.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
            </label>
            {ttl > 0 ? (
              <span className={styles.sheetNote}>This elevation lapses on its own; no cleanup is needed.</span>
            ) : null}
          </>
        ) : null}

        <div className={styles.sheetActions}>
          <Button variant="secondary" size="sm" onClick={onCancel}>
            Cancel
          </Button>
          <Button
            variant={granting ? 'primary' : 'destructive'}
            size="sm"
            onClick={() => onConfirm(granting ? role : INSTANCE_ROLE_NONE, ttl)}
          >
            {granting ? 'Grant authority' : 'Revoke authority'}
          </Button>
        </div>
      </div>
    </div>
  );
}

const GRID = 'minmax(220px, 2fr) minmax(140px, 1fr) 110px 120px';

const getStyles = (theme: VyzorixTheme) => ({
  notice: css({
    display: 'flex',
    alignItems: 'flex-start',
    gap: theme.spacing(1),
    padding: theme.spacing(1.5),
    marginBottom: theme.spacing(2),
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  panel: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: theme.spacing(2),
    marginBottom: theme.spacing(2),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
  }),
  panelTitle: css({ margin: 0, fontSize: theme.typography.base.fontSize, color: theme.colors.text.primary }),
  panelHint: css({ margin: 0, fontSize: theme.typography.sm.fontSize, color: theme.colors.text.disabled }),
  panelRow: css({ display: 'flex', gap: theme.spacing(1), flexWrap: 'wrap', alignItems: 'center' }),
  panelError: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.error.text }),
  input: css({
    flex: '1 1 200px',
    minWidth: 0,
    height: 32,
    padding: `0 ${theme.spacing(1.5)}`,
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    font: 'inherit',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
    '&:focus-visible': { outline: 'none', borderColor: theme.colors.primary.border },
  }),
  table: css({
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    overflow: 'hidden',
    background: theme.colors.background.primary,
  }),
  head: css({
    display: 'grid',
    gridTemplateColumns: GRID,
    gap: theme.spacing(1.5),
    padding: `${theme.spacing(1)} ${theme.spacing(2)}`,
    background: theme.colors.background.secondary,
    borderBottom: `1px solid ${theme.colors.border.medium}`,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.secondary,
    textTransform: 'uppercase',
    letterSpacing: '0.04em',
    [theme.breakpoints.down('md')]: { gridTemplateColumns: '1fr auto', '& > :nth-child(2)': { display: 'none' } },
  }),
  statusHead: css({ [theme.breakpoints.down('md')]: { display: 'none' } }),
  rows: css({ maxHeight: '56vh', overflowY: 'auto' }),
  row: css({
    display: 'grid',
    gridTemplateColumns: GRID,
    gap: theme.spacing(1.5),
    alignItems: 'center',
    padding: `${theme.spacing(1)} ${theme.spacing(2)}`,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    fontSize: theme.typography.sm.fontSize,
    [theme.breakpoints.down('md')]: { gridTemplateColumns: '1fr auto', '& > :nth-child(2)': { display: 'none' } },
  }),
  user: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0 }),
  email: css({ color: theme.colors.text.primary, fontWeight: theme.typography.fontWeightMedium, overflowWrap: 'anywhere' }),
  name: css({ color: theme.colors.text.disabled, overflowWrap: 'anywhere' }),
  role: css({ justifySelf: 'start' }),
  action: css({ display: 'flex', justifyContent: 'flex-end' }),
  scrim: css({
    position: 'fixed',
    inset: 0,
    zIndex: theme.zIndex.modal,
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    background: 'rgba(0,0,0,0.45)',
    padding: theme.spacing(2),
  }),
  sheet: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    width: '100%',
    maxWidth: 480,
    padding: theme.spacing(2.5),
    background: theme.colors.background.elevated,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    boxShadow: theme.shadows.z2,
  }),
  sheetTitle: css({ margin: 0, fontSize: theme.typography.lg.fontSize, color: theme.colors.text.primary }),
  sheetBody: css({ margin: 0, fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  sheetNote: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.disabled }),
  field: css({ display: 'flex', flexDirection: 'column', gap: 4 }),
  fieldLabel: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  select: css({
    height: 32,
    padding: `0 ${theme.spacing(1)}`,
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    font: 'inherit',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
  }),
  sheetActions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
});
