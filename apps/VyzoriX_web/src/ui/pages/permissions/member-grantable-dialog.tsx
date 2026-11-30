import { css } from '@emotion/css';
import { LoadingPlaceholder, Modal, Text, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { usePreferencesFormat } from '@/hooks/preferences';
import { useVyzorTranslation } from '@/hooks/i18n';
import {
  actionLabelKey,
  useGrantablePermissions,
  type OrganizationMember,
} from '@/hooks/permissions';
import { describeError } from '@/lib/error';
import { EmptySurface, StatusSurface } from '@/ui/components/shared/surface-state';
import { filterTableStyles } from '@/ui/components/shared/table';

export interface MemberGrantableDialogProps {
  organizationId: string;
  member: OrganizationMember;
  onDismiss: () => void;
}

export function MemberGrantableDialog({ organizationId, member, onDismiss }: MemberGrantableDialogProps) {
  const table = useStyles2(filterTableStyles);
  const styles = useStyles2(getStyles);
  const { t } = useVyzorTranslation();
  const { formatTimestamp } = usePreferencesFormat();
  const { permissions, isLoading, isError, error } = useGrantablePermissions(organizationId, member.user_id ?? '');
  const label = member.user_name || member.user_email || member.user_id || '';

  const sourceLabel = (source: string) => {
    switch (source) {
      case 'grant':
        return t('permissions.grantable.source.grant', { defaultValue: 'Direct grant' });
      case 'delegation':
        return t('permissions.grantable.source.delegation', { defaultValue: 'Delegated' });
      default:
        return t('permissions.grantable.source.role', { defaultValue: 'Role' });
    }
  };

  return (
    <Modal
      title={t('permissions.grantable.title', { defaultValue: 'Permissions {{name}} can grant', name: label })}
      isOpen
      onDismiss={onDismiss}
      hideCloseButton
    >
      <div className={styles.body}>
        <Text color="secondary" variant="sm">
          {t('permissions.grantable.subtitle', {
            defaultValue:
              'A member can grant what their role holds, or a permission a super admin marked delegable. Being granted a permission does not automatically let them grant it on.',
          })}
        </Text>

        {isLoading ? (
          <LoadingPlaceholder text={t('permissions.grantable.loading', { defaultValue: 'Loading permissions…' })} />
        ) : isError ? (
          <StatusSurface
            icon="alert-triangle"
            tone="error"
            title={t('permissions.grantable.error', { defaultValue: 'Could not load grantable permissions.' })}
            detail={describeError(error)}
          />
        ) : permissions.length === 0 ? (
          <EmptySurface
            illustration="access"
            title={t('permissions.grantable.empty.title', { defaultValue: 'Nothing to grant' })}
            detail={t('permissions.grantable.empty.detail', {
              defaultValue: 'This member cannot grant any permission right now.',
            })}
          />
        ) : (
          <div className={table.wrapper}>
            <table className={table.table}>
              <thead>
                <tr>
                  <th className={table.headCell}>{t('permissions.elevations.action', { defaultValue: 'Permission' })}</th>
                  <th className={table.headCell}>{t('permissions.elevations.scope', { defaultValue: 'Scope' })}</th>
                  <th className={table.headCell}>{t('permissions.grantable.source', { defaultValue: 'Source' })}</th>
                  <th className={table.headCell}>{t('permissions.elevations.expires', { defaultValue: 'Expires' })}</th>
                </tr>
              </thead>
              <tbody>
                {permissions.map((permission) => (
                  <tr key={`${permission.action}|${permission.scope}`}>
                    <td className={table.cell}>
                      {t(actionLabelKey(permission.action), { defaultValue: permission.action })}
                    </td>
                    <td className={table.cell}>
                      <span className={styles.mono}>{permission.scope}</span>
                    </td>
                    <td className={table.cell}>{sourceLabel(permission.source)}</td>
                    <td className={table.cell}>
                      {permission.expiresAt ? formatTimestamp(permission.expiresAt) : '—'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </Modal>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  body: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  mono: css({
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
});
