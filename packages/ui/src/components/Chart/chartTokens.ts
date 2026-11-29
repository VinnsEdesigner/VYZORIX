import { type VyzorixTheme } from '../../theme/types';

export function chartPalette(theme: VyzorixTheme): string[] {
  return [
    theme.colors.primary.text,
    theme.colors.info.text,
    theme.colors.success.text,
    theme.colors.warning.text,
    theme.colors.error.text,
    theme.colors.secondary.text,
    theme.colors.accent.text,
  ];
}

export function levelColor(theme: VyzorixTheme, level: string): string {
  switch (level) {
    case 'error':
      return theme.colors.error.text;
    case 'warn':
      return theme.colors.warning.text;
    case 'info':
      return theme.colors.primary.text;
    case 'debug':
      return theme.colors.text.disabled;
    default:
      return theme.colors.secondary.text;
  }
}

export function axisTick(theme: VyzorixTheme) {
  return {
    fill: theme.colors.text.disabled,
    fontSize: 11,
  } as const;
}

export function gridColor(theme: VyzorixTheme): string {
  return theme.colors.border.weak;
}

export function tooltipStyles(theme: VyzorixTheme) {
  return {
    background: theme.colors.background.elevated,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    boxShadow: theme.shadows.z2,
    padding: theme.spacing(1.5),
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
  } as const;
}
