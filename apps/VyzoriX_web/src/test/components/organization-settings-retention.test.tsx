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
import { RetentionPolicyTab } from '@/ui/pages/organization-settings/retention-policy-tab';

const { server } = setupIntegrationTest();

function capabilitiesHandler(org: string[]) {
  return http.get(/me\/capabilities/, () => HttpResponse.json({ personal: [], instance: [], org }));
}

function policyHandler(policy: Record<string, unknown>) {
  return http.get(/organizations\/[^/]+\/policy/, () => HttpResponse.json({ policy, defaults: {} }));
}

function renderTab() {
  const rootRoute = createRootRoute({ component: () => <RetentionPolicyTab /> });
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

describe('RetentionPolicyTab', () => {
  it('lists the three retention decisions', async () => {
    server.use(capabilitiesHandler(['settings.write:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getByText('Telemetry retention')).toBeInTheDocument());
    expect(screen.getByText('Activity log retention')).toBeInTheDocument();
    expect(screen.getByText('Device log retention')).toBeInTheDocument();
  });

  it('shows keep-forever when an organisation has set no retention', async () => {
    server.use(capabilitiesHandler(['settings.write:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getAllByText('Keep forever').length).toBe(3));
  });

  it('shows the day count an organisation chose', async () => {
    server.use(
      capabilitiesHandler(['settings.write:org:*']),
      policyHandler({ telemetry_retention_days: 30, audit_retention_days: 90 }),
    );

    renderTab();

    await waitFor(() => expect(screen.getByText('30 days')).toBeInTheDocument());
    expect(screen.getByText('90 days')).toBeInTheDocument();
    expect(screen.getByText('Keep forever')).toBeInTheDocument();
  });

  it('explains read-only access without settings.write', async () => {
    server.use(capabilitiesHandler(['settings.read:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getByText('Read only')).toBeInTheDocument());
  });

  it('does not show the read-only notice when the member may write', async () => {
    server.use(capabilitiesHandler(['settings.write:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getByText('Telemetry retention')).toBeInTheDocument());
    expect(screen.queryByText('Read only')).not.toBeInTheDocument();
  });
});
