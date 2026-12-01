import { describe, it, expect } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { TwoFactorSection } from '@/ui/pages/profile/two-factor-section';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();

function renderSection() {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <TwoFactorSection />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

function status(overrides: Record<string, unknown>) {
  server.use(
    http.get('/v1/auth/mfa/status', () =>
      HttpResponse.json({
        mfa_enabled: false,
        method: 'totp',
        backup_codes_remaining: 0,
        required_by_org: false,
        required_for_instance_admin: false,
        ...overrides,
      }),
    ),
  );
}

describe('TwoFactorSection', () => {
  it('is off and optional by default', async () => {
    renderSection();

    expect(await screen.findByText('Off')).toBeInTheDocument();
    expect(screen.getByText('Optional')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Set up' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Turn off' })).not.toBeInTheDocument();
  });

  it('enrols and shows the one-time backup codes', async () => {
    renderSection();

    fireEvent.click(await screen.findByRole('button', { name: 'Set up' }));

    expect(await screen.findByText('JBSWY3DPEHPK3PXP')).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('6-digit code'), { target: { value: '123456' } });
    fireEvent.click(screen.getByRole('button', { name: 'Verify and turn on' }));

    await waitFor(() => expect(screen.getAllByRole('listitem')).toHaveLength(8));
    expect(screen.getByText('bc-001')).toBeInTheDocument();
  });

  it('marks MFA required by the organisation and withholds turn off', async () => {
    status({ mfa_enabled: true, required_by_org: true, backup_codes_remaining: 4, enrolled_at: Date.now() });
    renderSection();

    expect(await screen.findByText('Required')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Turn off' })).toBeDisabled();
    expect(screen.getByText(/4 backup codes left/)).toBeInTheDocument();
  });

  it('turns MFA off with a TOTP code when it is optional', async () => {
    status({ mfa_enabled: true, required_by_org: false, backup_codes_remaining: 2, enrolled_at: Date.now() });
    renderSection();

    fireEvent.click(await screen.findByRole('button', { name: 'Turn off' }));
    fireEvent.change(screen.getByLabelText('6-digit code'), { target: { value: '123456' } });
    fireEvent.click(screen.getByRole('button', { name: 'Confirm turning off two-factor' }));

    await waitFor(() => expect(screen.queryByRole('button', { name: 'Confirm turning off two-factor' })).not.toBeInTheDocument());
  });

  it('replaces backup codes after proving possession', async () => {
    status({ mfa_enabled: true, backup_codes_remaining: 1, enrolled_at: Date.now() });
    renderSection();

    fireEvent.click(await screen.findByRole('button', { name: 'New backup codes' }));
    fireEvent.change(screen.getByLabelText('6-digit code'), { target: { value: '123456' } });
    fireEvent.click(screen.getByRole('button', { name: 'Confirm new backup codes' }));

    await waitFor(() => expect(screen.getAllByRole('listitem')).toHaveLength(8));
    expect(screen.getByText('new-bc-001')).toBeInTheDocument();
  });
});
