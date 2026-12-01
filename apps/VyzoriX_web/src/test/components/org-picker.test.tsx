import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen, fireEvent, within } from '@testing-library/react';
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
import { OrgPicker } from '@/ui/components/layout/org-picker';
import { useAuthStore } from '@/stores';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();
const theme = getThemeById('dark');

function buildRouter() {
  const rootRoute = createRootRoute({
    component: () => (
      <>
        <OrgPicker />
        <Outlet />
      </>
    ),
  });
  const routeTree = rootRoute.addChildren([
    createRoute({ getParentRoute: () => rootRoute, path: '/', component: () => <div>home page</div> }),
    createRoute({ getParentRoute: () => rootRoute, path: '/organizations/new', component: () => <div>new org</div> }),
  ]);

  return createRouter({ routeTree, history: createMemoryHistory({ initialEntries: ['/'] }) });
}

async function renderPicker() {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={theme}>
        <RouterProvider router={buildRouter()} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );

  await screen.findByText('home page');
}

function seedOrganizations() {
  server.use(
    http.get('/v1/organizations', () =>
      HttpResponse.json({
        organizations: [
          { id: 'org-1', name: 'Perms Org', created_by: 'user-test-1' },
          { id: 'org-2', name: 'Second Org', created_by: 'someone-else' },
        ],
      }),
    ),
  );
}

beforeEach(() => {
  useAuthStore.setState({
    isAuthenticated: true,
    organizationId: 'org-1',
    user: { id: 'user-test-1', name: 'Ada', email: 'ada@example.test', needs_organization: false },
  } as never);
});

describe('OrgPicker row actions', () => {
  it('shows the row action in the menu footer, outside the scrolling list', async () => {
    seedOrganizations();
    await renderPicker();

    fireEvent.click(await screen.findByTestId('org-picker'));
    fireEvent.click(await screen.findByRole('button', { name: 'Actions for Perms Org' }));

    // The action is rendered in the combobox footer, not as a popover nested in a
    // row: the menu is a modal sheet here, so a nested popover would render behind
    // it and take the sheet down. The footer only exists while the menu is open, so
    // finding the button *and* the options proves the sheet survived the click.
    const action = await screen.findByRole('button', { name: /Leave Perms Org/i });
    expect(action).toBeInTheDocument();
    expect(screen.getAllByRole('option').length).toBeGreaterThanOrEqual(2);
  });

  it('asks for confirmation before leaving', async () => {
    seedOrganizations();
    await renderPicker();

    fireEvent.click(await screen.findByTestId('org-picker'));
    fireEvent.click(await screen.findByRole('button', { name: 'Actions for Perms Org' }));
    fireEvent.click(await screen.findByRole('button', { name: /Leave Perms Org/i }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/Leave this organisation/i)).toBeInTheDocument();
    expect(within(dialog).getByText(/archived, not\s+deleted/i)).toBeInTheDocument();
  });

  it('refuses to leave the only organisation', async () => {
    server.use(
      http.get('/v1/organizations', () =>
        HttpResponse.json({ organizations: [{ id: 'org-1', name: 'Only Org', created_by: 'user-test-1' }] }),
      ),
    );
    await renderPicker();

    fireEvent.click(await screen.findByTestId('org-picker'));

    const trigger = await screen.findByRole('button', { name: 'Actions for Only Org' });
    expect(trigger).toBeDisabled();
  });
});
