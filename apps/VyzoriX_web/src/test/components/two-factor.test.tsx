import { describe, it, expect, beforeEach } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider, createRouter, createRootRoute, createMemoryHistory } from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore, useMfaSetupStore } from '@/stores';
import { MfaCard } from '@/ui/pages/profile/mfa/mfa-card';
import { MfaSetupPage } from '@/ui/pages/profile/mfa/mfa-setup-page';
import { MfaVerifyPage } from '@/ui/pages/profile/mfa/mfa-verify-page';
import { MfaBackupCodesPage } from '@/ui/pages/profile/mfa/mfa-backup-codes-page';
import { MfaDisablePage } from '@/ui/pages/profile/mfa/mfa-disable-page';
import { MfaRegeneratePage } from '@/ui/pages/profile/mfa/mfa-regenerate-page';

const { server } = setupIntegrationTest();

function renderPage(Component: React.ComponentType) {
  const rootRoute = createRootRoute({ component: () => <Component /> });
  const router = createRouter({
    routeTree: rootRoute,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  });

  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RouterProvider router={router} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

function status(overrides: Record<string, unknown> = {}) {
  return http.get('/v1/auth/mfa/status', () =>
    HttpResponse.json({
      mfa_enabled: false,
      method: 'totp',
      backup_codes_remaining: 0,
      required_by_org: false,
      required_for_instance_admin: false,
      ...overrides,
    }),
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
  useMfaSetupStore.getState().clear();
});

describe('MfaCard', () => {
  it('is off and optional by default', async () => {
    server.use(status());

    renderPage(MfaCard);

    expect(await screen.findByText('Off')).toBeInTheDocument();
    expect(screen.getByText('Optional')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Set up two-factor' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Turn off' })).not.toBeInTheDocument();
  });

  it('shows enabled details and withholds turn off when required', async () => {
    server.use(
      status({
        mfa_enabled: true,
        required_by_org: true,
        backup_codes_remaining: 4,
        enrolled_at: Date.now(),
        last_verified_at: Date.now(),
      }),
    );

    renderPage(MfaCard);

    expect(await screen.findByText('On')).toBeInTheDocument();
    expect(screen.getByText('Required')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Turn off' })).toBeDisabled();
    expect(screen.getByText('4 left')).toBeInTheDocument();
  });

  it('offers new codes and turn off when optional', async () => {
    server.use(
      status({ mfa_enabled: true, backup_codes_remaining: 2, enrolled_at: Date.now() }),
    );

    renderPage(MfaCard);

    expect(await screen.findByRole('button', { name: 'New backup codes' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Turn off' })).not.toBeDisabled();
  });
});

describe('MfaSetupPage', () => {
  it('starts enrollment and exposes the QR and setup key', async () => {
    server.use(
      status(),
      http.post('/v1/auth/mfa/enroll', () =>
        HttpResponse.json({
          enrollment_id: 'enr-1',
          secret: 'JBSWY3DPEHPK3PXP',
          uri: 'otpauth://totp/Vyzorix:test@example.com?secret=JBSWY3DPEHPK3PXP&issuer=Vyzorix',
          expires_at: Date.now() + 10 * 60_000,
        }),
      ),
    );

    renderPage(MfaSetupPage);

    expect(await screen.findByRole('img', { name: 'QR code for authenticator setup' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: "Can't scan? Show setup key" }));
    expect(screen.getByText('JBSWY3DPEHPK3PXP')).toBeInTheDocument();
  });
});

describe('MfaVerifyPage', () => {
  it('verifies the code and stores the one-time backup codes', async () => {
    useMfaSetupStore.setState({
      enrollment: {
        id: 'enr-1',
        secret: 'JBSWY3DPEHPK3PXP',
        uri: 'otpauth://totp/test',
        expiresAt: Date.now() + 10 * 60_000,
      },
    });
    server.use(
      status(),
      http.post('/v1/auth/mfa/verify-setup', () =>
        HttpResponse.json({ enabled: true, backup_codes: ['bc-001', 'bc-002'] }),
      ),
    );

    renderPage(MfaVerifyPage);

    const inputs = await screen.findAllByRole('textbox');
    for (let index = 0; index < inputs.length; index += 1) {
      fireEvent.change(inputs[index]!, { target: { value: String(index + 1) } });
    }

    await waitFor(() => expect(useMfaSetupStore.getState().codes).toEqual(['bc-001', 'bc-002']));
  });
});

describe('MfaBackupCodesPage', () => {
  it('shows the codes once and requires acknowledgement', async () => {
    useMfaSetupStore.setState({ codes: ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'], mode: 'setup' });

    renderPage(MfaBackupCodesPage);

    expect(await screen.findByRole('list', { name: 'Backup codes' })).toBeInTheDocument();
    expect(screen.getAllByRole('listitem')).toHaveLength(8);

    const done = screen.getByRole('button', { name: 'Done' });
    expect(done).toBeDisabled();
    fireEvent.click(screen.getByLabelText('I have saved these codes'));
    expect(done).not.toBeDisabled();
  });
});

describe('MfaDisablePage', () => {
  it('turns MFA off after a valid authenticator code', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      status({ mfa_enabled: true, backup_codes_remaining: 4 }),
      http.post('/v1/auth/mfa/disable', async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ success: true });
      }),
    );

    renderPage(MfaDisablePage);

    const inputs = await screen.findAllByRole('textbox');
    for (let index = 0; index < inputs.length; index += 1) {
      fireEvent.change(inputs[index]!, { target: { value: String(index + 1) } });
    }
    fireEvent.click(screen.getByRole('button', { name: 'Turn off' }));

    await waitFor(() => expect(body).toMatchObject({ code: '123456' }));
  });
});

describe('MfaRegeneratePage', () => {
  it('replaces the backup codes after proving possession', async () => {
    server.use(
      status({ mfa_enabled: true, backup_codes_remaining: 1 }),
      http.post('/v1/auth/mfa/regenerate-backup-codes', () =>
        HttpResponse.json({ backup_codes: ['new-1', 'new-2'] }),
      ),
    );

    renderPage(MfaRegeneratePage);

    const inputs = await screen.findAllByRole('textbox');
    for (let index = 0; index < inputs.length; index += 1) {
      fireEvent.change(inputs[index]!, { target: { value: String(index + 1) } });
    }
    fireEvent.click(screen.getByRole('button', { name: 'Replace codes' }));

    await waitFor(() => expect(useMfaSetupStore.getState().codes).toEqual(['new-1', 'new-2']));
  });
});
