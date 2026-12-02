import { css } from '@emotion/css';
import { useEffect, useState } from 'react';
import {
  Alert,
  Button,
  ConfirmModal,
  Field,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Switch,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import {
  membershipByKey,
  useMembershipPolicy,
  useUpdateMembershipPolicy,
} from '@/hooks/organization';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { PolicyLoadError, UnknownSettingSurface } from './policy-surfaces';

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
    section: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
    intro: css({ color: theme.colors.text.secondary, margin: 0, lineHeight: 1.5 }),
    row: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(2) }),
    actions: css({ display: 'flex', gap: theme.spacing(1), marginTop: theme.spacing(1) }),
    hint: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  };
}

export interface MembershipDetailPageProps {
  settingKey: string;
}

export function MembershipDetailPage({ settingKey }: MembershipDetailPageProps) {
  const styles = useStyles2(getStyles);
  const entry = membershipByKey(settingKey);
  const policy = useMembershipPolicy();
  const { saveKey, isSaving } = useUpdateMembershipPolicy();
  const { can, isLoading: capsLoading } = useCapabilities();

  const canWrite = can('settings.write', 'org:*');
  const readOnly = !capsLoading && !canWrite;

  const [enabled, setEnabled] = useState(policy.mfaRequired);
  const [days, setDays] = useState(String(policy.invitationExpiryDays));
  const [domains, setDomains] = useState(policy.allowedInvitationDomains.join(', '));
  const [failures, setFailures] = useState(String(policy.autoSuspendAfter));
  const [confirming, setConfirming] = useState(false);

  useEffect(() => {
    setEnabled(policy.mfaRequired);
    setDays(String(policy.invitationExpiryDays));
    setDomains(policy.allowedInvitationDomains.join(', '));
    setFailures(String(policy.autoSuspendAfter));
  }, [
    policy.isLoading,
    policy.mfaRequired,
    policy.invitationExpiryDays,
    policy.allowedInvitationDomains.join(','),
    policy.autoSuspendAfter,
  ]);

  if (!entry) return <UnknownSettingSurface subject="membership setting" />;
  if (policy.isLoading) return <LoadingPlaceholder text="Loading the membership policy…" />;
  if (policy.isError)
    return <PolicyLoadError subject="membership policy" error={policy.error} onRetry={() => void policy.refetch()} />;

  const parseCount = (raw: string, min: number, max: number): number | null => {
    const n = Number(raw);
    if (!Number.isInteger(n) || n < min || n > max) return null;
    return n;
  };

  const parseDomains = (): string[] => [
    ...new Set(
      domains
        .split(/[\s,]+/)
        .map((d) => d.trim().toLowerCase())
        .filter(Boolean),
    ),
  ];

  const daysValue = parseCount(days, 1, 30);
  const failuresValue = parseCount(failures, 1, 50);

  const invalid =
    (settingKey === 'invitation_expiry_days' && daysValue === null) ||
    (settingKey === 'auto_suspend_after' && failuresValue === null);

  const save = async () => {
    try {
      switch (settingKey) {
        case 'mfa_required':
          await saveKey('mfa_required', enabled);
          break;
        case 'invitation_expiry_days':
          await saveKey('invitation_expiry_days', daysValue);
          break;
        case 'allowed_invitation_domains':
          await saveKey('allowed_invitation_domains', parseDomains());
          break;
        case 'auto_suspend_after':
          await saveKey('auto_suspend_after', failuresValue);
          break;
      }
      notifySuccess('Membership policy saved', `${entry.title} now applies to every member.`);
    } catch (error) {
      notifyError('Could not save the policy', describeError(error));
    } finally {
      setConfirming(false);
    }
  };

  return (
    <>
      <section className={styles.panel}>
        <h3 className={styles.panelTitle}>{entry.title}</h3>
        <div className={styles.section}>
          <p className={styles.intro}>{entry.description}</p>

          {readOnly ? (
            <InfoBox title="Read only">
              You can only see this setting.
            </InfoBox>
          ) : null}

          {settingKey === 'mfa_required' ? (
            <Field label="Required" description="Applied to every member of this organisation.">
              <div className={styles.row}>
                <Switch
                  role="switch"
                  aria-label="Require two-factor authentication"
                  checked={enabled}
                  disabled={readOnly || isSaving}
                  onChange={(event) => setEnabled(event.target.checked)}
                />
                <Text variant="sm">{enabled ? 'Required' : 'Not required'}</Text>
              </div>
            </Field>
          ) : null}

          {settingKey === 'invitation_expiry_days' ? (
            <Field label="Valid for" description="Between 1 and 30 days.">
              <Input
                type="number"
                min={1}
                max={30}
                value={days}
                disabled={readOnly || isSaving}
                invalid={daysValue === null}
                onChange={(event) => setDays(event.target.value)}
              />
            </Field>
          ) : null}

          {settingKey === 'allowed_invitation_domains' ? (
            <Field
              label="Allowed domains"
              description="Comma or space separated. Leave empty to allow any domain."
            >
              <Input
                value={domains}
                disabled={readOnly || isSaving}
                placeholder="acme.io, acme.co.uk"
                onChange={(event) => setDomains(event.target.value)}
              />
            </Field>
          ) : null}

          {settingKey === 'auto_suspend_after' ? (
            <Field label="Suspend after" description="Between 1 and 50 consecutive failures.">
              <Input
                type="number"
                min={1}
                max={50}
                value={failures}
                disabled={readOnly || isSaving}
                invalid={failuresValue === null}
                onChange={(event) => setFailures(event.target.value)}
              />
            </Field>
          ) : null}

          {invalid ? (
            <Alert title="That value is out of range" severity="warning">
              Use a whole number inside the range shown above.
            </Alert>
          ) : null}

          <span className={styles.hint}>
            Changing this applies to every member of this organisation, whatever their role.
          </span>

          {readOnly ? null : (
            <div className={styles.actions}>
              <Button
                variant="primary"
                disabled={isSaving || invalid}
                loading={isSaving}
                onClick={() => setConfirming(true)}
              >
                Save
              </Button>
            </div>
          )}
        </div>
      </section>

      <ConfirmModal
        isOpen={confirming}
        title="Apply this to the whole organisation?"
        body={`${entry.title} will change for every member, whatever their role.`}
        confirmText="Save"
        isConfirming={isSaving}
        onConfirm={() => void save()}
        onDismiss={() => setConfirming(false)}
      />
    </>
  );
}
