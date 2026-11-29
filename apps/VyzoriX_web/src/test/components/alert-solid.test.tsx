import { describe, it, expect } from 'vitest';
import { render } from '@testing-library/react';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { Alert } from '@vyzorix/ui';

describe('Alert solid variant', () => {
  const renderWith = (solid: boolean) =>
    render(
      <ThemeContext.Provider value={getThemeById('light')}>
        <Alert title="Saved" severity="success" solid={solid}>
          Preferences saved
        </Alert>
      </ThemeContext.Provider>,
    );

  it('solid uses the opaque elevated surface, not the tint', () => {
    const { container } = renderWith(true);
    const el = container.querySelector('[role="alert"]') as HTMLElement;
    const bg = getComputedStyle(el).backgroundColor;
    const theme = getThemeById('light');
    console.log('solid bg =', bg, '| elevated =', theme.colors.background.elevated, '| subtle =', theme.colors.success.subtleBackground);

    expect(bg).toBe('rgb(255, 255, 255)');
    expect(bg).not.toContain('rgba');
  });

  it('default (non-solid) keeps the translucent tint for inline alerts', () => {
    const { container } = renderWith(false);
    const el = container.querySelector('[role="alert"]') as HTMLElement;
    const bg = getComputedStyle(el).backgroundColor;

    expect(bg).toContain('rgba');
    expect(bg).not.toBe('rgb(255, 255, 255)');
  });
});
