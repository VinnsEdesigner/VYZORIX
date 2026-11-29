import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import {
  Alert,
  Icon,
  InfoBox,
  LoadingPlaceholder,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import {
  NOTIFICATION_POLICY_UI,
  SEVERITY_FLOOR_OPTIONS,
  useNotificationPolicy,
} from '@/hooks/organization';

function floorLabel(floor: string): string {
  return SEVERITY_FLOOR_OPTIONS.find((option) => option.value === floor)?.label ?? 'Info';
}

function getStyles(theme: VyzorixTheme) {
  return {
    panel: css({
      display: 'flex',
      flexDirection: 'column',
      gap: theme.spacing(1),
      padding: theme.spacing(2.5),
      background: theme.colors.background.primary,
      borderRadius: theme.shape.radius.lg,
    }),
    panelTitle: css({
      margin: 0,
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
    info: css({
      display: 'flex',
      flexDirection: 'column',
      gap: theme.spacing(0.25),
      flex: 1,
      minWidth: 0,
    }),
    summary: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    status: css({
      flexShrink: 0,
      color: theme.colors.text.secondary,
      fontSize: theme.typography.sm.fontSize,
      whiteSpace: 'nowrap',
    }),
    chevron: css({ flexShrink: 0, color: theme.colors.text.disabled, display: 'inline-flex' }),
  };
}

export function NotificationPolicyTab() {
  const styles = useStyles2(getStyles);
  const policy = useNotificationPolicy();
  const { can, isLoading: capsLoading } = useCapabilities();

  const canWrite = can('settings.write', 'org:*');
  const readOnly = !capsLoading && !canWrite;

  if (policy.isLoading) return <LoadingPlaceholder text="Loading the notification policy…" />;
  if (policy.isError)
    return <Alert title="Could not load the notification policy" severity="error" />;

  return (
    <>
      {readOnly ? (
        <InfoBox title="Read only">
          You can see what this organisation delivers, but changing it requires the settings.write
          permission.
        </InfoBox>
      ) : null}

      <section className={styles.panel}>
        <h3 className={styles.panelTitle}>Notifications</h3>
        <div className={styles.rows}>
          {NOTIFICATION_POLICY_UI.map((entry) => (
            <Link
              key={entry.key}
              to="/settings/notifications/$key"
              params={{ key: entry.key }}
              className={styles.row}
            >
              <span className={styles.info}>
                <Text weight="medium">{entry.title}</Text>
                <span className={styles.summary}>{entry.summary}</span>
              </span>
              <span className={styles.status}>{floorLabel(policy.severityFloor)} and above</span>
              <span className={styles.chevron}>
                <Icon name="chevron-right" size="lg" />
              </span>
            </Link>
          ))}
        </div>
      </section>
    </>
  );
}
