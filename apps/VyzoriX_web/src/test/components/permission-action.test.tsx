import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import {
  PermissionButton,
  usePermissionAction,
} from '@/ui/components/shared/permission-action';

const { server } = setupIntegrationTest();

function capabilitiesHandler(org: string[]) {
  return http.get(/me\/capabilities/, () =>
    HttpResponse.json({ personal: [], instance: [], org, instance_role: 'none' }),
  );
}

function renderWithProviders(ui: React.ReactNode) {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>{ui}</ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

function ActionProbe({ action, scope }: { action: string; scope?: string }) {
  const { allowed, isLoading } = usePermissionAction(action, scope);
  return <span>{isLoading ? 'loading' : allowed ? 'allowed' : 'denied'}</span>;
}

beforeEach(() => {
  useAuthStore.setState({ organizationId: 'org-1', isAuthenticated: true } as never);
});

describe('shared permission action gate', () => {
  it('reports allowed only when the action is granted at the scope', async () => {
    server.use(capabilitiesHandler(['service_accounts.write:org:*']));

    renderWithProviders(<ActionProbe action="service_accounts.write" />);

    await waitFor(() => expect(screen.getByText('allowed')).toBeInTheDocument());
  });

  it('reports denied when the action is absent', async () => {
    server.use(capabilitiesHandler(['service_accounts.read:org:*']));

    renderWithProviders(<ActionProbe action="service_accounts.write" />);

    await waitFor(() => expect(screen.getByText('denied')).toBeInTheDocument());
  });

  it('denies an action held on a different scope', async () => {
    server.use(capabilitiesHandler(['devices.write:devices:imei:1']));

    renderWithProviders(<ActionProbe action="devices.write" scope="devices:imei:2" />);

    await waitFor(() => expect(screen.getByText('denied')).toBeInTheDocument());
  });

  it('hides the button when the action is denied', async () => {
    server.use(capabilitiesHandler([]));

    renderWithProviders(
      <>
        <ActionProbe action="service_accounts.write" />
        <PermissionButton action="service_accounts.write">Add service account</PermissionButton>
      </>,
    );

    await waitFor(() => expect(screen.getByText('denied')).toBeInTheDocument());
    expect(screen.queryByRole('button', { name: 'Add service account' })).not.toBeInTheDocument();
  });

  it('shows the button when the action is granted', async () => {
    server.use(capabilitiesHandler(['service_accounts.write:org:*']));

    renderWithProviders(
      <PermissionButton action="service_accounts.write">Add service account</PermissionButton>,
    );

    expect(await screen.findByRole('button', { name: 'Add service account' })).toBeInTheDocument();
  });
});
