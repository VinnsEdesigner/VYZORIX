import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores/auth-store';
import { RouterProvider, createRouter, createRootRoute, createMemoryHistory } from '@tanstack/react-router';
import { CapabilityPolicyTab } from '@/ui/pages/organization-settings/capability-policy-tab';

const { server } = setupIntegrationTest();

function capabilitiesHandler(org: string[]) {
  return http.get(/me\/capabilities/, () => HttpResponse.json({ personal: [], instance: [], org }));
}

function policyHandler(policy: Record<string, unknown>) {
  return http.get(/organizations\/[^/]+\/policy/, () =>
    HttpResponse.json({ policy, defaults: {} }),
  );
}

function renderTab() {
  const rootRoute = createRootRoute({ component: () => <CapabilityPolicyTab /> });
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

describe('CapabilityPolicyTab', () => {
  it('lists the capabilities by their friendly names, not machine actions', async () => {
    server.use(capabilitiesHandler(['settings.write:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getByText('Interactive terminal')).toBeInTheDocument());
    expect(screen.getByText('Device commands')).toBeInTheDocument();
    expect(screen.getByText('External device access')).toBeInTheDocument();
    expect(screen.getByText('Device notifications')).toBeInTheDocument();

    expect(screen.queryByText(/devices\.shell\.write/)).not.toBeInTheDocument();
    expect(screen.queryByText(/devices\.notifications\.read/)).not.toBeInTheDocument();
  });

  it('shows a permanently disabled capability as switched off', async () => {
    server.use(
      capabilitiesHandler(['settings.write:org:*']),
      policyHandler({ disabled_capabilities: ['devices.shell.write'] }),
    );

    renderTab();

    await waitFor(() => expect(screen.getByText('Switched off')).toBeInTheDocument());
  });

  it('describes a windowed schedule in words', async () => {
    server.use(
      capabilitiesHandler(['settings.write:org:*']),
      policyHandler({
        capability_schedules: {
          'devices.shell.write': {
            mode: 'windowed',
            windows: [{ days: [1, 2, 3, 4, 5], startMinute: 1080, endMinute: 360 }],
          },
        },
      }),
    );

    renderTab();

    await waitFor(() => expect(screen.getByText(/Off 5 days, 18:00–06:00/)).toBeInTheDocument());
  });

  it('explains read-only access without settings.write', async () => {
    server.use(capabilitiesHandler(['settings.read:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getByText('Read only')).toBeInTheDocument());
  });

  it('does not show the read-only notice when the member may write', async () => {
    server.use(capabilitiesHandler(['settings.write:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getByText('Interactive terminal')).toBeInTheDocument());
    expect(screen.queryByText('Read only')).not.toBeInTheDocument();
  });
});
