import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider, createRouter, createRootRoute, createMemoryHistory } from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { AdminServiceAccountsPage } from '@/ui/pages/admin-service-accounts/admin-service-accounts-page';

const { server } = setupIntegrationTest();

function capabilitiesHandler(org: string[]) {
  return http.get(/me\/capabilities/, () =>
    HttpResponse.json({ personal: [], instance: [], org, instance_role: 'none' }),
  );
}

function emptyAccountsHandler() {
  return http.get(/\/service-accounts(\?|$)/, () =>
    HttpResponse.json({ service_accounts: [] }),
  );
}

function renderPage() {
  const rootRoute = createRootRoute({ component: () => <AdminServiceAccountsPage /> });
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

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
});

describe('service accounts page actions', () => {
  it('hides create when the member only has read access', async () => {
    server.use(capabilitiesHandler(['service_accounts.read:org:*']), emptyAccountsHandler());

    renderPage();

    expect(await screen.findByText('No service accounts yet')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add service account' })).not.toBeInTheDocument();
  });

  it('shows the MFA policy surface when the organisation requires it', async () => {
    server.use(
      capabilitiesHandler(['service_accounts.read:org:*']),
      http.get(/\/service-accounts(\?|$)/, () =>
        HttpResponse.json(
          {
            error: {
              code: 'AUTH_MFA_REQUIRED',
              message: 'multi-factor authentication must be enrolled for this organisation',
            },
          },
          { status: 403 },
        ),
      ),
    );

    renderPage();

    expect(await screen.findByText('Two-factor authentication required')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Set up two-factor authentication' })).toBeInTheDocument();
  });

  it('shows create when the member may write service accounts', async () => {
    server.use(capabilitiesHandler(['service_accounts.write:org:*']), emptyAccountsHandler());

    renderPage();

    expect(await screen.findByRole('button', { name: 'Add service account' })).toBeInTheDocument();
  });
});
