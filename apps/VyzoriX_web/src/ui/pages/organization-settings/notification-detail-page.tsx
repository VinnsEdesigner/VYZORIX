import { css } from '@emotion/css';
import { useEffect, useState } from 'react';
import {
  Button,
  ConfirmModal,
  Field,
  InfoBox,
  LoadingPlaceholder,
  RadioButtonGroup,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import {
  SEVERITY_FLOOR_OPTIONS,
  notificationPolicyByKey,
  useNotificationPolicy,
  useUpdateOrgPolicy,
  type SeverityFloor,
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
    hint: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    actions: css({ display: 'flex', gap: theme.spacing(1), marginTop: theme.spacing(1) }),
    option: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.25) }),
    optionHint: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  };
}

export interface NotificationDetailPageProps {
  settingKey: string;
}

export function NotificationDetailPage({ settingKey }: NotificationDetailPageProps) {
  const styles = useStyles2(getStyles);
  const entry = notificationPolicyByKey(settingKey);
  const policy = useNotificationPolicy();
  const { saveKey, isSaving } = useUpdateOrgPolicy();
  const { can, isLoading: capsLoading } = useCapabilities();

  const canWrite = can('settings.write', 'org:*');
  const readOnly = !capsLoading && !canWrite;

  const [floor, setFloor] = useState<SeverityFloor>(policy.severityFloor);
  const [confirming, setConfirming] = useState(false);

  useEffect(() => {
    setFloor(policy.severityFloor);
  }, [policy.isLoading, policy.severityFloor]);

  if (!entry) return <UnknownSettingSurface subject="notification setting" />;
  if (policy.isLoading) return <LoadingPlaceholder text="Loading the notification policy…" />;
  if (policy.isError)
    return <PolicyLoadError subject="notification policy" error={policy.error} onRetry={() => void policy.refetch()} />;

  const save = async () => {
    try {
      await saveKey('notify_severity_floor', floor);
      notifySuccess(
        'Notification policy saved',
        `Every member now receives ${floor} and above on every channel.`,
      );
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
              You can only see what this organisation delivers.
            </InfoBox>
          ) : null}

          <Field
            label="Deliver"
            description="Applied before any channel is chosen, so it suppresses every channel at once."
          >
            <RadioButtonGroup<SeverityFloor>
              aria-label="Severity floor"
              value={floor}
              onChange={setFloor}
              options={SEVERITY_FLOOR_OPTIONS.map((option) => ({
                value: option.value,
                label: option.label,
              }))}
            />
          </Field>

          <div className={styles.option}>
            <Text variant="sm">
              {SEVERITY_FLOOR_OPTIONS.find((option) => option.value === floor)?.label} and above
            </Text>
            <span className={styles.optionHint}>
              {SEVERITY_FLOOR_OPTIONS.find((option) => option.value === floor)?.hint}
            </span>
          </div>

          <span className={styles.hint}>
            Changing this applies to every member of this organisation, on every channel. It
            suppresses; it never escalates.
          </span>

          {readOnly ? null : (
            <div className={styles.actions}>
              <Button
                variant="primary"
                disabled={isSaving}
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
        body={`Every member will receive ${floor} and above on every notification channel.`}
        confirmText="Save"
        isConfirming={isSaving}
        onConfirm={() => void save()}
        onDismiss={() => setConfirming(false)}
      />
    </>
  );
}
