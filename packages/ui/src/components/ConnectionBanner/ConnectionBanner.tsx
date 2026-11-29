import type { ReactNode } from 'react';
import { css, cx } from '@emotion/css';
import { type VyzorixTheme } from '../../theme/types';
import { useStyles2 } from '../../theme/ThemeContext';
import { Icon, type IconName } from '../Icon';

export type ConnectionTone = 'offline' | 'recovering' | 'online';

export interface ConnectionBannerProps {
  tone: ConnectionTone;
  title: string;
  detail?: ReactNode;
  actions?: ReactNode;
  className?: string;
  /** Dismiss hides the banner; it does not change connectivity. */
  onDismiss?: () => void;
}

const TONE: Record<ConnectionTone, { icon: IconName; color: 'error' | 'warning' | 'success' }> = {
  offline: { icon: 'wifi-off', color: 'error' },
  recovering: { icon: 'refresh-cw', color: 'warning' },
  online: { icon: 'check-circle', color: 'success' },
};

/**
 * ConnectionBanner tells a person the app cannot reach the server, and what to do about it.
 *
 * It is pinned to the top of the viewport rather than placed in the page flow, because the
 * failure it reports is not page-specific: every request on every screen is affected, and a
 * banner that scrolled away would be missed at exactly the moment it matters.
 *
 * It is deliberately not a toast. A toast disappears; "you are offline" does not stop being
 * true because the notification timed out. The banner stays until the state changes or the
 * person dismisses it, and it is announced (`role="status"`, `aria-live`) rather than only
 * being visible, so a screen-reader user is told the same thing.
 *
 * Visually it is its own surface, not a severity tint: a solid background, a hairline border
 * and a raised shadow, with the tone carried by a coloured rail and icon. A translucent alert
 * tint would sit on top of the console's own chrome and read as washed out; a banner pinned
 * across the whole viewport has to hold its own edge.
 */
export function ConnectionBanner({ tone, title, detail, actions, className, onDismiss }: ConnectionBannerProps) {
  const styles = useStyles2(getStyles);
  const { icon, color } = TONE[tone];
  const rail = color === 'error' ? styles.railError : color === 'warning' ? styles.railWarning : styles.railSuccess;
  const tint = color === 'error' ? styles.iconError : color === 'warning' ? styles.iconWarning : styles.iconSuccess;

  return (
    <div className={cx(styles.banner, className)} role="status" aria-live="polite">
      <span className={cx(styles.rail, rail)} aria-hidden="true" />
      <span className={cx(styles.icon, tint)} aria-hidden="true">
        <Icon name={icon} size="md" />
      </span>
      <div className={styles.body}>
        <span className={styles.title}>{title}</span>
        {detail ? <span className={styles.detail}>{detail}</span> : null}
      </div>
      {actions ? <div className={styles.actions}>{actions}</div> : null}
      {onDismiss ? (
        <button type="button" className={styles.dismiss} aria-label="Dismiss" onClick={onDismiss}>
          <Icon name="x" size="sm" />
        </button>
      ) : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  banner: css({
    position: 'fixed',
    top: 0,
    left: 0,
    right: 0,
    zIndex: theme.zIndex.tooltip + 1,
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    // Left padding leaves room for the tone rail, which is absolutely positioned so it can
    // run the full height of the banner without affecting the row layout.
    padding: `${theme.spacing(1.5)} ${theme.spacing(2)} ${theme.spacing(1.5)} ${theme.spacing(2.5)}`,
    background: theme.colors.background.elevated,
    borderBottom: `1px solid ${theme.colors.border.medium}`,
    boxShadow: theme.shadows.z2,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
    [theme.breakpoints.down('md')]: { flexWrap: 'wrap' },
  }),
  rail: css({
    position: 'absolute',
    top: 0,
    bottom: 0,
    left: 0,
    width: 3,
  }),
  railError: css({ background: theme.colors.error.main }),
  railWarning: css({ background: theme.colors.warning.main }),
  railSuccess: css({ background: theme.colors.success.main }),
  icon: css({ display: 'flex', flexShrink: 0 }),
  iconError: css({ color: theme.colors.error.text }),
  iconWarning: css({ color: theme.colors.warning.text }),
  iconSuccess: css({ color: theme.colors.success.text }),
  body: css({ display: 'flex', alignItems: 'baseline', gap: theme.spacing(1), flexWrap: 'wrap', minWidth: 0, flex: 1 }),
  title: css({ fontWeight: theme.typography.fontWeightMedium, color: theme.colors.text.primary }),
  detail: css({ color: theme.colors.text.secondary }),
  actions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexShrink: 0 }),
  dismiss: css({
    display: 'flex',
    background: 'none',
    border: 'none',
    padding: theme.spacing(0.5),
    cursor: 'pointer',
    color: theme.colors.text.disabled,
    '&:hover': { color: theme.colors.text.primary },
  }),
});
