import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createMemoryHistory,
} from '@tanstack/react-router';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores/auth-store';
import { MembershipPolicyTab } from '@/ui/pages/organization-settings/membership-policy-tab';

const { server } = setupIntegrationTest();

function capabilitiesHandler(org: string[]) {
  return http.get(/me\/capabilities/, () => HttpResponse.json({ personal: [], instance: [], org }));
}

function policyHandler(policy: Record<string, unknown>) {
  return http.get(/organizations\/[^/]+\/policy/, () => HttpResponse.json({ policy, defaults: {} }));
}

function renderTab() {
  const rootRoute = createRootRoute({ component: () => <MembershipPolicyTab /> });
  const router = createRouter({
    routeTree: rootRoute,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  });

  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <RouterProvider router={router} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({
    isAuthenticated: true,
    sessionChecked: true,
    organizationId: 'org-1',
  } as never);
});

describe('MembershipPolicyTab', () => {
  it('lists the four membership decisions by their friendly names', async () => {
    server.use(capabilitiesHandler(['settings.write:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() =>
      expect(screen.getByText('Require two-factor authentication')).toBeInTheDocument(),
    );
    expect(screen.getByText('Invitation expiry')).toBeInTheDocument();
    expect(screen.getByText('Allowed invitation domains')).toBeInTheDocument();
    expect(screen.getByText('Lock out after failed logins')).toBeInTheDocument();

    expect(screen.queryByText(/mfa_required/)).not.toBeInTheDocument();
    expect(screen.queryByText(/auto_suspend_after/)).not.toBeInTheDocument();
  });

  it('shows each setting at its schema default when nothing is set', async () => {
    server.use(capabilitiesHandler(['settings.write:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getByText('Not required')).toBeInTheDocument());
    expect(screen.getByText('7 days')).toBeInTheDocument();
    expect(screen.getByText('Any domain')).toBeInTheDocument();
    expect(screen.getByText('After 5 failures')).toBeInTheDocument();
  });

  it('reflects configured values', async () => {
    server.use(
      capabilitiesHandler(['settings.write:org:*']),
      policyHandler({
        mfa_required: true,
        invitation_expiry_days: 1,
        allowed_invitation_domains: ['acme.io', 'acme.co.uk'],
        auto_suspend_after: 3,
      }),
    );

    renderTab();

    await waitFor(() => expect(screen.getByText('Required')).toBeInTheDocument());
    expect(screen.getByText('1 day')).toBeInTheDocument();
    expect(screen.getByText('acme.io, acme.co.uk')).toBeInTheDocument();
    expect(screen.getByText('After 3 failures')).toBeInTheDocument();
  });

  it('explains read-only access without settings.write', async () => {
    server.use(capabilitiesHandler(['settings.read:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getByText('Read only')).toBeInTheDocument());
  });

  it('does not show the read-only notice when the member may write', async () => {
    server.use(capabilitiesHandler(['settings.write:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() =>
      expect(screen.getByText('Require two-factor authentication')).toBeInTheDocument(),
    );
    expect(screen.queryByText('Read only')).not.toBeInTheDocument();
  });
});
