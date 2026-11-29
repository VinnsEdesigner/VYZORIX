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
import { NotificationPolicyTab } from '@/ui/pages/organization-settings/notification-policy-tab';

const { server } = setupIntegrationTest();

function capabilitiesHandler(org: string[]) {
  return http.get(/me\/capabilities/, () => HttpResponse.json({ personal: [], instance: [], org }));
}

function policyHandler(policy: Record<string, unknown>) {
  return http.get(/organizations\/[^/]+\/policy/, () => HttpResponse.json({ policy, defaults: {} }));
}

function renderTab() {
  const rootRoute = createRootRoute({ component: () => <NotificationPolicyTab /> });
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

describe('NotificationPolicyTab', () => {
  it('lists the severity floor setting', async () => {
    server.use(capabilitiesHandler(['settings.write:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getByText('Notification severity floor')).toBeInTheDocument());
  });

  it('defaults to Info and above when the organisation has set no floor', async () => {
    server.use(capabilitiesHandler(['settings.write:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getByText('Info and above')).toBeInTheDocument());
  });

  it('reports a critical floor in words', async () => {
    server.use(
      capabilitiesHandler(['settings.write:org:*']),
      policyHandler({ notify_severity_floor: 'critical' }),
    );

    renderTab();

    await waitFor(() => expect(screen.getByText('Critical and above')).toBeInTheDocument());
  });

  it('explains read-only access without settings.write', async () => {
    server.use(capabilitiesHandler(['settings.read:org:*']), policyHandler({}));

    renderTab();

    await waitFor(() => expect(screen.getByText('Read only')).toBeInTheDocument());
  });
});
