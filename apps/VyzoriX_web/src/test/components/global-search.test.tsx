import { describe, it, expect, beforeEach } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider, createRouter, createRootRoute, createMemoryHistory } from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { GlobalSearch } from '@/ui/components/layout/global-search';

const { server } = setupIntegrationTest();

function capabilitiesHandler(org: string[]) {
  return http.get(/me\/capabilities/, () =>
    HttpResponse.json({ personal: [], instance: [], org, instance_role: 'none' }),
  );
}

function searchHandler(results: unknown[] = []) {
  return http.get(/\/search/, () => HttpResponse.json({ results, query: '' }));
}

function renderSearch() {
  const rootRoute = createRootRoute({ component: () => <GlobalSearch /> });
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

describe('global search', () => {
  it('is always shown, even without a data-resource permission', async () => {
    server.use(capabilitiesHandler([]), searchHandler());

    renderSearch();

    expect(await screen.findByRole('combobox')).toBeInTheDocument();
  });

  it('searches application pages without a resource permission', async () => {
    server.use(capabilitiesHandler([]), searchHandler());

    renderSearch();
    fireEvent.change(await screen.findByRole('combobox'), { target: { value: 'profil' } });

    expect((await screen.findAllByText('Profile')).length).toBeGreaterThan(0);
  });

  it('adds data results when the member has the resource permission', async () => {
    server.use(
      capabilitiesHandler(['devices.read:devices:*']),
      searchHandler([{ type: 'device', id: 'dev-1', title: 'Device One' }]),
    );

    renderSearch();
    fireEvent.change(await screen.findByRole('combobox'), { target: { value: 'device' } });

    expect(await screen.findByText('Device One')).toBeInTheDocument();
    expect(screen.getAllByText('Devices').length).toBeGreaterThan(0);
  });
});
