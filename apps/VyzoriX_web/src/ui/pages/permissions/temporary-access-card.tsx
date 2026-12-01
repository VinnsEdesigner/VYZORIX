import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { Button, Card, ConfirmModal, LoadingPlaceholder, Text, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCurrentUser } from '@/hooks/_shared';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useVyzorTranslation } from '@/hooks/i18n';
import {
  actionLabelKey,
  canManageRole,
  isSelf,
  useElevations,
  useRevokeElevation,
  type ElevationView,
  type OrganizationMember,
} from '@/hooks/permissions';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { filterTableStyles } from '@/ui/components/shared/table';
import { EmptySurface, StatusSurface } from '@/ui/components/shared/surface-state';

export interface TemporaryAccessCardProps {
  organizationId: string;
  members: OrganizationMember[];
  onGrant: () => void;
}

function remainingLabel(expiresAt: number): string {
  const minutes = Math.max(0, Math.ceil((expiresAt - Date.now()) / 60_000));
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.round(minutes / 60);
  if (hours < 48) return `${hours}h`;

  return `${Math.round(hours / 24)}d`;
}

export function TemporaryAccessCard({ organizationId, members, onGrant }: TemporaryAccessCardProps) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const capabilities = useCapabilities();
  const currentUser = useCurrentUser();
  const { t } = useVyzorTranslation();
  const { elevations, isLoading, isError, error, refetch } = useElevations(organizationId);
  const revoke = useRevokeElevation(organizationId);
  const [revokeTarget, setRevokeTarget] = useState<ElevationView | null>(null);

  const memberById = useMemo(
    () => new Map(members.map((member) => [member.user_id, member])),
    [members],
  );
  const active = elevations.filter((elevation) => elevation.revokedAt === null && elevation.expiresAt > Date.now());
  const canGrant = capabilities.can('members.write');

  const revokeOne = async (elevation: ElevationView) => {
    const member = memberById.get(elevation.userId);
    const label = member?.user_name || member?.user_email || elevation.userId;
    try {
      await revoke.revoke(elevation.id);
      notifySuccess(t('permissions.elevations.revokedToast', { defaultValue: 'Temporary access revoked' }), label);
    } catch {
      notifyError(t('permissions.elevations.revokeFailed', { defaultValue: 'Could not revoke access' }), label);
    } finally {
      setRevokeTarget(null);
    }
  };

  return (
    <>
      <Card heading={t('permissions.elevations.title', { defaultValue: 'Temporary access' })}>
      <div className={styles.header}>
        <Text color="secondary" variant="sm">
          {t('permissions.elevations.subtitle', {
            defaultValue: 'Time-boxed permissions that lapse on their own',
          })}
        </Text>
        <span className={table.actionBarSpacer} />
        {canGrant ? (
          <Button variant="secondary" size="sm" icon="clock" onClick={onGrant}>
            {t('permissions.elevations.grant', { defaultValue: 'Grant access' })}
          </Button>
        ) : null}
      </div>

      {isLoading ? (
        <LoadingPlaceholder text={t('permissions.elevations.loading', { defaultValue: 'Loading temporary access…' })} />
      ) : isError ? (
        <StatusSurface
          icon="alert-triangle"
          tone="error"
          title={t('permissions.elevations.error', { defaultValue: 'Could not load temporary access.' })}
          detail={describeError(error)}
          actions={
            <Button variant="secondary" size="sm" onClick={() => void refetch()}>
              {t('permissions.retry', { defaultValue: 'Retry' })}
            </Button>
          }
        />
      ) : active.length === 0 ? (
        <EmptySurface
          illustration="access"
          title={t('permissions.elevations.empty.title', { defaultValue: 'No temporary access' })}
          detail={t('permissions.elevations.empty.detail', {
            defaultValue: 'Grant a lower-role member one permission for a limited time. It lapses automatically.',
          })}
          actions={
            canGrant ? (
              <Button variant="primary" size="sm" onClick={onGrant}>
                {t('permissions.elevations.grant', { defaultValue: 'Grant access' })}
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className={table.wrapper}>
          <table className={table.table}>
            <thead>
              <tr>
                <th className={table.headCell}>{t('permissions.elevations.member', { defaultValue: 'Member' })}</th>
                <th className={table.headCell}>{t('permissions.elevations.action', { defaultValue: 'Permission' })}</th>
                <th className={table.headCell}>{t('permissions.elevations.scope', { defaultValue: 'Scope' })}</th>
                <th className={table.headCell}>{t('permissions.elevations.expires', { defaultValue: 'Expires' })}</th>
                <th className={table.headCell} />
              </tr>
            </thead>
            <tbody>
              {active.map((elevation) => {
                const member = memberById.get(elevation.userId);
                const manageable = member
                  ? canManageRole(capabilities.myRole, member.role) && !isSelf(currentUser.id, member.user_id)
                  : false;

                return (
                  <tr key={elevation.id}>
                    <td className={table.cell}>
                      {member?.user_name || member?.user_email || elevation.userId}
                    </td>
                    <td className={table.cell}>
                      {t(actionLabelKey(elevation.action), { defaultValue: elevation.action })}
                      {elevation.delegable ? (
                        <span className={styles.delegable}>
                          {t('permissions.elevations.delegable', { defaultValue: 'Delegable' })}
                        </span>
                      ) : null}
                    </td>
                    <td className={table.cell}>
                      <span className={styles.mono}>{elevation.scope}</span>
                    </td>
                    <td className={table.cell}>
                      {t('permissions.elevations.expiresIn', {
                        defaultValue: 'in {{time}}',
                        time: remainingLabel(elevation.expiresAt),
                      })}
                    </td>
                    <td className={table.cell}>
                      {canGrant && manageable ? (
                        <Button
                          variant="destructive"
                          fill="text"
                          size="sm"
                          loading={revoke.isPending}
                          onClick={() => setRevokeTarget(elevation)}
                        >
                          {t('permissions.elevations.revoke', { defaultValue: 'Revoke' })}
                        </Button>
                      ) : null}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      </Card>
      <ConfirmModal
        isOpen={Boolean(revokeTarget)}
        title={t('permissions.elevations.revokeTitle', { defaultValue: 'Revoke temporary access?' })}
        body={t('permissions.elevations.revokeBody', {
          defaultValue: 'Remove {{permission}} from {{name}} now? They lose it immediately.',
          permission: revokeTarget ? t(actionLabelKey(revokeTarget.action), { defaultValue: revokeTarget.action }) : '',
          name: revokeTarget
            ? memberById.get(revokeTarget.userId)?.user_name ||
              memberById.get(revokeTarget.userId)?.user_email ||
              revokeTarget.userId
            : '',
        })}
        confirmText={t('permissions.elevations.revoke', { defaultValue: 'Revoke' })}
        destructive
        isConfirming={revoke.isPending}
        onConfirm={() => {
          if (revokeTarget) void revokeOne(revokeTarget);
        }}
        onDismiss={() => setRevokeTarget(null)}
      />
    </>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  header: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(2),
    marginBottom: theme.spacing(1.5),
    flexWrap: 'wrap',
  }),
  mono: css({
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  delegable: css({
    marginLeft: theme.spacing(1),
    padding: `0 ${theme.spacing(0.75)}`,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
});
