import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import {
  Combobox,
  ConfirmModal,
  Icon,
  IconButton,
  useStyles2,
  type ComboboxOption,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useLeaveOrganization, useOrganizations } from '@/hooks/organization';
import { useSelectOrganization } from '@/hooks/auth';
import { useVyzorTranslation } from '@/hooks/i18n';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { useAuthStore } from '@/stores';
import { MAX_CREATED_ORGS } from '@/lib/organization/limits';

/**
 * Organisation picker for the top bar. Switching is client-side only: the active
 * organisation travels as the X-Organization-ID header and every generated query
 * key is prefixed with it, so a change re-renders the tree onto the new tenant's
 * cache entries rather than re-fetching the old ones.
 *
 * Each row carries a ••• that selects the row's action. The action is rendered in
 * the menu **footer**, not as a nested popover: the app runs the overlay provider
 * in sheet mode, so the picker's menu is a modal sheet, and a portal rendered from
 * a row would land behind that modal (invisible) and take the sheet down with it.
 * The footer is inside the sheet, so it works in both presentations.
 *
 * The only action today is leaving: the server archives the membership rather than
 * deleting it, so the organisation keeps its records and an invitation later
 * restores the same membership.
 */
export function OrgPicker() {
  const { t } = useVyzorTranslation();
  const navigate = useNavigate();
  const organizationId = useAuthStore((s) => s.organizationId);
  const userId = useAuthStore((s) => s.user?.id);
  const setOrganization = useAuthStore((s) => s.setOrganization);
  const { data, isLoading, isError } = useOrganizations();
  const selectOrganization = useSelectOrganization();
  const leave = useLeaveOrganization();
  const [open, setOpen] = useState(false);
  const [actionOrgId, setActionOrgId] = useState<string | null>(null);
  const [leavingId, setLeavingId] = useState<string | null>(null);

  const organizations = useMemo(
    () => (data?.organizations ?? []).filter((org) => Boolean(org.id)),
    [data],
  );

  const options = useMemo<ComboboxOption[]>(
    () =>
      organizations.map((org) => {
        const id = org.id as string;
        const name = org.name ?? id;
        // Leaving your last organisation would leave you with nowhere to go.
        const isOnlyOrg = organizations.length <= 1;

        return {
          value: id,
          label: name,
          description: org.description,
          icon: 'globe' as const,
          trailing: (
            <IconButton
              name="more-horizontal"
              aria-label={t('shell.organizationActions', {
                defaultValue: 'Actions for {{name}}',
                name,
              })}
              variant="secondary"
              fill="text"
              size="sm"
              disabled={isOnlyOrg}
              onClick={(event) => {
                // Keep the picker open: the action appears in the footer below.
                event.stopPropagation();
                event.preventDefault();
                setActionOrgId(id);
              }}
            />
          ),
        };
      }),
    [organizations, t],
  );

  const ownedCount = useMemo(
    () => organizations.filter((org) => org.created_by && org.created_by === userId).length,
    [organizations, userId],
  );
  const canCreate = ownedCount < MAX_CREATED_ORGS;

  const styles = useStyles2(getStyles);
  const actionOrg = organizations.find((org) => org.id === actionOrgId);
  const leavingOrg = organizations.find((org) => org.id === leavingId);

  if (isLoading || isError || options.length === 0) {
    return null;
  }

  const confirmLeave = () => {
    if (!leavingId) return;

    const target = leavingId;
    const name = leavingOrg?.name ?? undefined;
    const remaining = organizations.filter((org) => org.id !== target);
    setLeavingId(null);

    leave.mutate(target, {
      onSuccess: () => {
        notifySuccess(t('shell.leftOrganization', { defaultValue: 'You left the organisation' }), name);

        // Move off the organisation we just left: another one if there is one,
        // otherwise no selection (the server reports needs_organization).
        const next = remaining[0]?.id;
        if (next) {
          selectOrganization.mutate({ data: { organization_id: next } });
        } else {
          setOrganization(null);
          void navigate({ to: '/' });
        }
      },
      onError: (error) =>
        notifyError(
          t('shell.leaveFailed', { defaultValue: 'Could not leave the organisation' }),
          (error as { message?: string })?.message,
        ),
    });
  };

  return (
    <div className={styles.root}>
      <Combobox
        aria-label={t('shell.organization')}
        data-testid="org-picker"
        value={organizationId}
        options={options}
        onChange={(next) => {
          if (!next || next === organizationId) return;
          // The session owns the active organisation, so the switch has to go
          // through the API before the header changes; see useSelectOrganization.
          selectOrganization.mutate({ data: { organization_id: next } });
        }}
        isClearable={false}
        disabled={selectOrganization.isPending}
        searchable={options.length > 6}
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          if (!next) setActionOrgId(null);
        }}
        footer={
          <>
            {actionOrg ? (
              <button
                type="button"
                className={styles.destructiveAction}
                onClick={() => {
                  setLeavingId(actionOrg.id as string);
                  setActionOrgId(null);
                  setOpen(false);
                }}
              >
                <Icon name="log-out" size="sm" />
                {t('shell.leaveOrganizationNamed', {
                  defaultValue: 'Leave {{name}}',
                  name: actionOrg.name ?? actionOrg.id,
                })}
              </button>
            ) : null}
            {canCreate ? (
              <button
                type="button"
                className={styles.createAction}
                onClick={() => {
                  setOpen(false);
                  void navigate({ to: '/organizations/new' });
                }}
              >
                <Icon name="plus" size="sm" />
                {t('shell.createOrganization', { defaultValue: 'Create organisation' })}
              </button>
            ) : null}
          </>
        }
      />

      <ConfirmModal
        isOpen={Boolean(leavingId)}
        title={t('shell.leaveOrganization', { defaultValue: 'Leave this organisation' })}
        body={
          <>
            Leave <strong>{leavingOrg?.name ?? 'this organisation'}</strong>? Your membership is archived, not
            deleted: the organisation keeps its devices, records and settings exactly as they are, and an
            invitation later puts you back where you left off. You lose access until then.
          </>
        }
        confirmText={t('shell.leaveConfirm', { defaultValue: 'Leave' })}
        destructive
        isConfirming={leave.isPending}
        onDismiss={() => setLeavingId(null)}
        onConfirm={confirmLeave}
      />
    </div>
  );
}

function getStyles(theme: VyzorixTheme) {
  return {
    // The picker stays in the bar at every width. Hiding it below `md` left
    // small screens with no way to change organisation at all, so it shrinks
    // instead: the label truncates and the combobox keeps working.
    root: css({
      flex: '0 1 auto',
      minWidth: 0,
      maxWidth: 240,
      [theme.breakpoints.down('md')]: {
        maxWidth: 150,
      },
      [theme.breakpoints.down('sm')]: {
        maxWidth: 108,
      },
    }),
    createAction: css({
      display: 'flex',
      alignItems: 'center',
      gap: theme.spacing(1),
      width: '100%',
      padding: theme.spacing(1),
      border: 'none',
      borderRadius: theme.shape.radius.sm,
      background: 'transparent',
      color: theme.colors.text.primary,
      textAlign: 'left',
      cursor: 'pointer',
      '&:hover': { background: theme.colors.action.hover },
    }),
    destructiveAction: css({
      display: 'flex',
      alignItems: 'center',
      gap: theme.spacing(1),
      width: '100%',
      padding: theme.spacing(1),
      border: 'none',
      borderRadius: theme.shape.radius.sm,
      background: 'transparent',
      color: theme.colors.error.text,
      textAlign: 'left',
      cursor: 'pointer',
      '&:hover': { background: theme.colors.action.hover },
    }),
  };
}
