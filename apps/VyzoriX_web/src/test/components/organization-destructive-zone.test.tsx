import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createMemoryHistory,
} from '@tanstack/react-router';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores/auth-store';
import { OrganizationDestructiveZone } from '@/ui/pages/organization-settings/organization-destructive-zone';

function renderZone(lifecycle = 'active') {
  const rootRoute = createRootRoute({
    component: () => (
      <OrganizationDestructiveZone
        organizationId="org-1"
        organizationName="Acme"
        lifecycle={lifecycle}
        onDeleted={() => undefined}
      />
    ),
  });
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

function setRole(role: string) {
  useAuthStore.setState({
    isAuthenticated: true,
    sessionChecked: true,
    organizationId: 'org-1',
    user: {
      id: 'u1',
      email: 'a@acme.io',
      name: 'A',
      organizations: [{ id: 'org-1', name: 'Acme', role }],
      selected_organization: { id: 'org-1', name: 'Acme', role },
    },
  } as never);
}

beforeEach(() => {
  setRole('super_admin');
});

describe('OrganizationDestructiveZone', () => {
  it('offers pause and delete to a super admin', async () => {
    setRole('super_admin');

    renderZone();

    await waitFor(() => expect(screen.getByText('Pause this organisation')).toBeInTheDocument());
    expect(screen.getByText('Delete this organisation')).toBeInTheDocument();
  });

  it('shows the current state beside the pause control', async () => {
    setRole('super_admin');

    renderZone('inactive');

    await waitFor(() => expect(screen.getByText('Resume this organisation')).toBeInTheDocument());
    expect(screen.getByText('Paused')).toBeInTheDocument();
  });

  it('explains that pausing is not deletion', async () => {
    setRole('super_admin');

    renderZone();

    await waitFor(() => expect(screen.getByText('Pause this organisation')).toBeInTheDocument());
    expect(screen.getByText(/No data is deleted, and no device is touched\./)).toBeInTheDocument();
  });

  it('renders read-only for a member who may not pause or delete', async () => {
    setRole('admin');

    renderZone();

    await waitFor(() => expect(screen.getByText('Danger zone')).toBeInTheDocument());
    expect(screen.queryByRole('button', { name: /^pause$/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^delete$/i })).not.toBeInTheDocument();
    expect(screen.getByText(/reserved for the organisation/i)).toBeInTheDocument();
  });

  it('disables both actions once the organisation is deleted', async () => {
    setRole('super_admin');

    renderZone('archived');

    await waitFor(() => expect(screen.getByText('This organisation has been deleted')).toBeInTheDocument());
    expect(screen.getByRole('button', { name: /^pause$/i })).toBeDisabled();
    expect(screen.getByRole('button', { name: /^delete$/i })).toBeDisabled();
  });

  it('gives a plain admin no live pause or delete control', async () => {
    setRole('admin');

    renderZone();

    await waitFor(() => expect(screen.getByText('Danger zone')).toBeInTheDocument());
    expect(screen.queryByRole('button', { name: /^pause$/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^delete$/i })).not.toBeInTheDocument();
    expect(screen.getByText(/your role here is admin/)).toBeInTheDocument();
  });
});
