import { css, cx } from '@emotion/css';
import { type VyzorixTheme } from '../../theme/types';
import { useStyles2 } from '../../theme/ThemeContext';
import { Icon, type IconName } from '../Icon';
import { Text } from '../Text';

export type AlertSeverity = 'error' | 'warning' | 'success' | 'info';

export interface AlertProps {
  title: string;
  severity?: AlertSeverity;
  children?: React.ReactNode;

  actions?: React.ReactNode;
  className?: string;
  onRemove?: () => void;
  /**
   * solid renders the alert on the page surface instead of the severity tint.
   *
   * The tint is alpha-based, so over a dark page it reads as translucent and over a busy one
   * it shows what is behind it. A toast floats above content and must be legible on its own,
   * so it asks for the solid variant; the severity still reads from the border and icon.
   */
  solid?: boolean;
}

const SEVERITY_ICON: Record<AlertSeverity, IconName> = {
  error: 'alert-circle',
  warning: 'alert-triangle',
  success: 'check-circle',
  info: 'info',
};

function getStyles(theme: VyzorixTheme, severity: AlertSeverity, solid: boolean) {
  const rich = theme.colors[severity === 'error' ? 'error' : severity === 'warning' ? 'warning' : severity];
  return {
    alert: css({
      display: 'flex',
      gap: theme.spacing(1.5),
      padding: theme.spacing(1.5),
      borderRadius: theme.shape.radius.default,
      background: solid ? theme.colors.background.elevated : rich.subtleBackground,
      border: `1px solid ${solid ? rich.border : rich.subtleBorder}`,
      color: solid ? theme.colors.text.primary : rich.text,
      ...(solid ? { boxShadow: theme.shadows.z2 } : {}),
    }),
    body: css({ flex: 1, display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
    actions: css({ display: 'flex', gap: theme.spacing(1), marginTop: theme.spacing(0.5) }),
    // The icon keeps the severity colour when the surface is neutral.
    icon: css({ color: rich.text, display: 'flex', flexShrink: 0 }),
  };
}

export function Alert({ title, severity = 'info', children, actions, className, onRemove, solid = false }: AlertProps) {
  const styles = useStyles2(getStyles, severity, solid);

  return (
    <div role="alert" className={cx(styles.alert, className)}>
      <span className={styles.icon} aria-hidden={solid ? true : undefined}>
        <Icon name={SEVERITY_ICON[severity]} size="md" />
      </span>
      <div className={styles.body}>
        <Text variant="base" weight="medium" element="div" color={severity === 'error' ? 'error' : 'primary'}>
          {title}
        </Text>
        {children ? <Text variant="sm" color="secondary">{children}</Text> : null}
        {actions ? <div className={styles.actions}>{actions}</div> : null}
      </div>
      {onRemove ? (
        <button type="button" aria-label="Dismiss" onClick={onRemove} style={{ background: 'none', border: 'none', cursor: 'pointer', color: 'inherit' }}>
          <Icon name="x" size="sm" />
        </button>
      ) : null}
    </div>
  );
}
