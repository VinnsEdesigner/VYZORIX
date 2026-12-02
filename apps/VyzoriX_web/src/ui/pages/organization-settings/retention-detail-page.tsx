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
  AUDIT_RETENTION_FLOOR_DAYS,
  retentionByKey,
  useRetentionPolicy,
  useUpdateOrgPolicy,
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

export interface RetentionDetailPageProps {
  settingKey: string;
}

export function RetentionDetailPage({ settingKey }: RetentionDetailPageProps) {
  const styles = useStyles2(getStyles);
  const entry = retentionByKey(settingKey);
  const policy = useRetentionPolicy();
  const { saveKey, isSaving } = useUpdateOrgPolicy();
  const { can, isLoading: capsLoading } = useCapabilities();

  const canWrite = can('settings.write', 'org:*');
  const readOnly = !capsLoading && !canWrite;

  const currentDays = (): number => {
    switch (settingKey) {
      case 'telemetry_retention_days':
        return policy.telemetryRetentionDays;
      case 'audit_retention_days':
        return policy.auditRetentionDays;
      case 'log_retention_days':
        return policy.logRetentionDays;
      default:
        return 0;
    }
  };

  const [keepForever, setKeepForever] = useState(currentDays() === 0);
  const [days, setDays] = useState(String(currentDays() || AUDIT_RETENTION_FLOOR_DAYS));
  const [confirming, setConfirming] = useState(false);

  useEffect(() => {
    const current = currentDays();
    setKeepForever(current === 0);
    setDays(String(current || AUDIT_RETENTION_FLOOR_DAYS));
  }, [
    policy.isLoading,
    policy.telemetryRetentionDays,
    policy.auditRetentionDays,
    policy.logRetentionDays,
  ]);

  if (!entry) return <UnknownSettingSurface subject="retention setting" />;
  if (policy.isLoading) return <LoadingPlaceholder text="Loading the retention policy…" />;
  if (policy.isError) return <PolicyLoadError subject="retention policy" error={policy.error} onRetry={() => void policy.refetch()} />;

  const floor = settingKey === 'audit_retention_days' ? AUDIT_RETENTION_FLOOR_DAYS : 1;
  const parsed = Number(days);
  const daysValue =
    Number.isInteger(parsed) && parsed >= floor && parsed <= entry.max ? parsed : null;
  const invalid = !keepForever && daysValue === null;

  const save = async () => {
    try {
      await saveKey(settingKey, keepForever ? 0 : daysValue);
      notifySuccess('Retention policy saved', `${entry.title} now applies to every member.`);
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

          <Field
            label="Keep data"
            description="A scheduled sweep deletes anything older than the window. It runs per organisation and never touches another tenant's rows."
          >
            <div className={styles.row}>
              <Switch
                role="switch"
                aria-label="Keep forever"
                checked={keepForever}
                disabled={readOnly || isSaving}
                onChange={(event) => setKeepForever(event.target.checked)}
              />
              <Text variant="sm">{keepForever ? 'Forever' : 'For a set number of days'}</Text>
            </div>
          </Field>

          {!keepForever ? (
            <Field
              label="Days to keep"
              description={
                settingKey === 'audit_retention_days'
                  ? `Between ${floor} and ${entry.max} days. Below ${floor} is refused, so the trail cannot be erased faster than policy allows.`
                  : `Between ${floor} and ${entry.max} days.`
              }
            >
              <Input
                type="number"
                min={floor}
                max={entry.max}
                value={days}
                disabled={readOnly || isSaving}
                invalid={daysValue === null}
                onChange={(event) => setDays(event.target.value)}
              />
            </Field>
          ) : null}

          {invalid ? (
            <Alert title="That value is out of range" severity="warning">
              Use a whole number between {floor} and {entry.max}.
            </Alert>
          ) : null}

          <span className={styles.hint}>
            Changing this applies to every member of this organisation. Deletion is permanent.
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
        body={`${entry.title} will change for every member. Data older than the window will be deleted permanently.`}
        confirmText="Save"
        isConfirming={isSaving}
        onConfirm={() => void save()}
        onDismiss={() => setConfirming(false)}
      />
    </>
  );
}
