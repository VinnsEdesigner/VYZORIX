import { describe, expect, it, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import { authContext } from '@vyzorix/api-client';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { resetPermissionsStore } from '../msw/vyzor-msw-handlers-permissions';
import { TEST_ADMIN_ID, TEST_ORG_ID } from '../fixtures/permissions-fixtures';
import { useAuthStore } from '@/stores';
import { PermissionsPage } from '@/ui/pages/permissions/permissions-page';

const { server } = setupIntegrationTest();

function capabilitiesHandler(grants: string[]) {
  return http.get(/me\/capabilities/, () =>
    HttpResponse.json({ personal: [], instance: [], org: grants, instance_role: 'none' }),
  );
}

function seedAdmin() {
  authContext.setFromMeResponse({
    id: TEST_ADMIN_ID,
    email: 'oscar@acme.io',
    name: 'Oscar Porter',
    organizations: [{ id: TEST_ORG_ID, name: 'Acme', role: 'super_admin' }],
    selected_organization: { id: TEST_ORG_ID, name: 'Acme', role: 'super_admin' },
  });
  useAuthStore.setState({
    isAuthenticated: true,
    organizationId: TEST_ORG_ID,
    user: {
      id: TEST_ADMIN_ID,
      name: 'Oscar Porter',
      email: 'oscar@acme.io',
      needs_organization: false,
      organizations: [{ id: TEST_ORG_ID, name: 'Acme', role: 'super_admin' }],
    },
  } as never);
}

function renderPermissions() {
  const root = createRootRoute({ component: () => <Outlet /> });
  const index = createRoute({ getParentRoute: () => root, path: '/', component: () => <div>home page</div> });
  const permissions = createRoute({
    getParentRoute: () => root,
    path: '/permissions',
    component: () => <PermissionsPage tab="members" />,
  });
  const router = createRouter({
    routeTree: root.addChildren([index, permissions]),
    history: createMemoryHistory({ initialEntries: ['/permissions'] }),
  });

  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RouterProvider router={router} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetPermissionsStore();
  seedAdmin();
});

describe('PermissionsPage gates', () => {
  it('refuses the page without members.read', async () => {
    server.use(capabilitiesHandler([]));
    renderPermissions();

    expect(await screen.findByText("You don't have access to this page")).toBeInTheDocument();
    expect(screen.queryByText('Sam Okafor')).not.toBeInTheDocument();
  });

  it('renders Members with members.read', async () => {
    server.use(capabilitiesHandler(['members.read:org:*']));
    renderPermissions();

    expect(await screen.findByText('Sam Okafor')).toBeInTheDocument();
  });

  it('refuses the page to an audit-only caller, since audit is no longer a permissions tab', async () => {
    server.use(capabilitiesHandler(['audit.read:org:*']));
    renderPermissions();

    expect(await screen.findByText("You don't have access to this page")).toBeInTheDocument();
  });
});
