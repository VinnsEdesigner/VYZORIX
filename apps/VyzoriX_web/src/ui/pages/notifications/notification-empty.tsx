import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { emptyStateAvatar } from '@/lib/avatar';

export type NotificationEmptyVariant = 'inbox' | 'devices' | 'filtered';

const ILLUSTRATION = {
  inbox: 'notificationInbox',
  devices: 'notificationDevices',
  filtered: 'notificationFiltered',
} as const;

export interface NotificationEmptyProps {
  variant: NotificationEmptyVariant;
  title: string;
  detail?: string;
}

export function NotificationEmpty({ variant, title, detail }: NotificationEmptyProps) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.wrap} role="status">
      <img
        src={emptyStateAvatar(ILLUSTRATION[variant], 320)}
        alt=""
        aria-hidden="true"
        className={styles.art}
        width={160}
        height={160}
        draggable={false}
      />
      <p className={styles.title}>{title}</p>
      {detail ? <p className={styles.detail}>{detail}</p> : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: theme.spacing(1),
    padding: theme.spacing(4),
    textAlign: 'center',
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.lg,
    background: theme.colors.background.primary,
  }),
  art: css({ width: 160, height: 160, userSelect: 'none' }),
  title: css({
    margin: 0,
    fontSize: theme.typography.md.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  detail: css({
    margin: 0,
    maxWidth: 420,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
    color: theme.colors.text.secondary,
  }),
});
