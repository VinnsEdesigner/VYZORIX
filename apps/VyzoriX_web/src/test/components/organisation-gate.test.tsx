import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { OrganisationGate } from '@/ui/components/layout/organisation-gate';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();

function buildRouter() {
  const rootRoute = createRootRoute({
    component: () => (
      <OrganisationGate>
        <div>console content</div>
      </OrganisationGate>
    ),
  });
  const routeTree = rootRoute.addChildren([
    createRoute({ getParentRoute: () => rootRoute, path: '/', component: () => <Outlet /> }),
  ]);

  return createRouter({ routeTree, history: createMemoryHistory({ initialEntries: ['/'] }) });
}

function renderGate() {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RouterProvider router={buildRouter()} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

function seedOrganizations(organizations: unknown[]) {
  server.use(http.get('/v1/organizations', () => HttpResponse.json({ organizations })));
}

describe('OrganisationGate', () => {
  it('shows the existing creation page when the account has no organisation', async () => {
    seedOrganizations([]);
    renderGate();

    expect(await screen.findByRole('heading', { name: 'Create organisation' })).toBeInTheDocument();
    expect(screen.queryByText('console content')).not.toBeInTheDocument();
  });

  it('renders the routed console when the account has an organisation', async () => {
    seedOrganizations([{ id: 'org-1', name: 'Acme', role: 'super_admin' }]);
    renderGate();

    expect(await screen.findByText('console content')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Create organisation' })).not.toBeInTheDocument();
  });
});
