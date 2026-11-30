import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';

export function StatePill({ label }: { label: string }) {
  const styles = useStyles2(getStyles);
  return <span className={styles.pill}>{label}</span>;
}

const getStyles = (theme: VyzorixTheme) => ({
  pill: css({
    display: 'inline-flex',
    alignItems: 'center',
    padding: `2px ${theme.spacing(1)}`,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.4,
    whiteSpace: 'nowrap',
    [theme.breakpoints.down('sm')]: {
      padding: `1px ${theme.spacing(0.5)}`,
    },
  }),
});
