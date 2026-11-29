import { useState } from 'react';
import { css } from '@emotion/css';
import {
  Alert,
  Button,
  ConfirmModal,
  Field,
  Input,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { useDeleteOrganization, useOrgLifecycleChange } from '@/hooks/organization';

export interface OrganizationDestructiveZoneProps {
  organizationId: string;
  organizationName: string;
  lifecycle: string;
  onDeleted: () => void;
}

function getStyles(theme: VyzorixTheme) {
  return {
    zone: css({
      display: 'flex',
      flexDirection: 'column',
      gap: theme.spacing(1),
      padding: theme.spacing(2.5),
      background: theme.colors.background.primary,
      borderRadius: theme.shape.radius.lg,
      border: `1px solid ${theme.colors.border.weak}`,
    }),
    heading: css({
      margin: 0,
      fontSize: theme.typography.h6.fontSize,
      fontWeight: theme.typography.fontWeightMedium,
      color: theme.colors.error.text,
    }),
    lede: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, lineHeight: 1.6 }),
    row: css({
      display: 'flex',
      alignItems: 'center',
      gap: theme.spacing(2),
      paddingTop: theme.spacing(1.5),
      borderTop: `1px solid ${theme.colors.border.weak}`,
      '&:first-of-type': { borderTop: 'none', paddingTop: 0 },
    }),
    info: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.25), flex: 1, minWidth: 0 }),
    summary: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, lineHeight: 1.5 }),
    status: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, whiteSpace: 'nowrap' }),
    paused: css({ color: theme.colors.warning.text }),
  };
}

export function OrganizationDestructiveZone({
  organizationId,
  organizationName,
  lifecycle,
  onDeleted,
}: OrganizationDestructiveZoneProps) {
  const styles = useStyles2(getStyles);
  const { myRole, isLoading } = useCapabilities();
  const { setPaused, isPausing, isResuming } = useOrgLifecycleChange();
  const remove = useDeleteOrganization();

  const [pauseOpen, setPauseOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [confirmName, setConfirmName] = useState('');

  const paused = lifecycle === 'inactive';
  const archived = lifecycle === 'archived';

  const isSuperAdmin = myRole === 'super_admin';
  const nameConfirmed = confirmName.trim() === organizationName.trim();

  if (isLoading) return null;

  if (!isSuperAdmin) {
    return (
      <section className={styles.zone}>
        <h3 className={styles.heading}>Danger zone</h3>
        <p className={styles.lede}>
          Pausing and deleting an organisation change what every member can do, so both are
          reserved for the organisation&rsquo;s super admin. You can see this section but not act
          on it{myRole ? ` — your role here is ${myRole}` : ''}.
        </p>
      </section>
    );
  }

  const togglePause = async () => {
    try {
      await setPaused(organizationId, !paused);
      notifySuccess(
        paused ? 'Organisation resumed' : 'Organisation paused',
        paused
          ? 'Members can use this organisation again.'
          : 'Members are locked out until it is resumed. Nothing is deleted.',
      );
    } catch (error) {
      notifyError(paused ? 'Could not resume the organisation' : 'Could not pause the organisation', describeError(error));
    } finally {
      setPauseOpen(false);
    }
  };

  const doDelete = async () => {
    try {
      await remove.mutateAsync({ id: organizationId });
      notifySuccess('Organisation deleted', `${organizationName} and its memberships have been removed.`);
      onDeleted();
    } catch (error) {
      notifyError('Could not delete the organisation', describeError(error));
    } finally {
      setDeleteOpen(false);
    }
  };

  return (
    <>
      <section className={styles.zone}>
        <h3 className={styles.heading}>Danger zone</h3>
        <p className={styles.lede}>
          Both of these affect every member of the organisation. Neither is reversible from this
          page, so each asks you to confirm first.
        </p>

        <div className={styles.row}>
          <span className={styles.info}>
            <Text weight="medium">{paused ? 'Resume this organisation' : 'Pause this organisation'}</Text>
            <span className={styles.summary}>
              {paused
                ? 'Members are currently locked out. Resuming restores their access immediately.'
                : 'Members keep their membership but cannot use anything in this organisation until it is resumed. No data is deleted, and no device is touched.'}
            </span>
          </span>
          <span className={css(styles.status, paused && styles.paused)}>{paused ? 'Paused' : 'Active'}</span>
          <Button
            variant="secondary"
            size="sm"
            icon={paused ? 'play' : 'pause'}
            disabled={archived || isPausing || isResuming}
            loading={isPausing || isResuming}
            onClick={() => setPauseOpen(true)}
          >
            {paused ? 'Resume' : 'Pause'}
          </Button>
        </div>

        <div className={styles.row}>
          <span className={styles.info}>
            <Text weight="medium">Delete this organisation</Text>
            <span className={styles.summary}>
              Removes the organisation, its memberships and its pending invitations, and revokes
              every member&rsquo;s session. Its devices are deregistered, not erased, and can be
              recovered within the retention window.
            </span>
          </span>
          <Button
            variant="primary"
            size="sm"
            icon="trash"
            disabled={archived || remove.isPending}
            loading={remove.isPending}
            onClick={() => {
              setConfirmName('');
              setDeleteOpen(true);
            }}
          >
            Delete
          </Button>
        </div>

        {archived ? (
          <Alert severity="warning" title="This organisation has been deleted">
            It is no longer reachable. The row is kept so the deletion stays auditable.
          </Alert>
        ) : null}
      </section>

      <ConfirmModal
        isOpen={pauseOpen}
        title={paused ? 'Resume this organisation?' : 'Pause this organisation?'}
        body={
          paused
            ? `Every member of ${organizationName} can use it again immediately.`
            : `Every member of ${organizationName} will be locked out until it is resumed. No data is deleted.`
        }
        confirmText={paused ? 'Resume' : 'Pause'}
        isConfirming={isPausing || isResuming}
        onConfirm={() => void togglePause()}
        onDismiss={() => setPauseOpen(false)}
      />

      <ConfirmModal
        isOpen={deleteOpen}
        title="Delete this organisation?"
        body={
          <div className={css({ display: 'flex', flexDirection: 'column', gap: 12 })}>
            <span>
              This removes {organizationName} and every membership in it, expires its invitations
              and signs out its members. This cannot be undone from the console.
            </span>
            <Field label={`Type “${organizationName}” to confirm`}>
              <Input
                value={confirmName}
                autoComplete="off"
                onChange={(event) => setConfirmName(event.target.value)}
                placeholder={organizationName}
              />
            </Field>
          </div>
        }
        confirmText="Delete organisation"
        destructive
        confirmDisabled={!nameConfirmed}
        isConfirming={remove.isPending}
        onConfirm={() => void doDelete()}
        onDismiss={() => setDeleteOpen(false)}
      />
    </>
  );
}
