import { describe, it, expect } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { InstanceAdminsPage } from '@/ui/pages/instance-admins/instance-admins-page';

const { server } = setupIntegrationTest();

function capabilities(instanceRole: string, instance: string[] = []) {
  return http.get(/me\/capabilities/, () =>
    HttpResponse.json({ personal: [], instance, org: [], instance_role: instanceRole }),
  );
}

function renderPage() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <InstanceAdminsPage />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('InstanceAdminsPage', () => {
  it('refuses the page to a caller without instance authority', async () => {
    server.use(capabilities('none', ['org.list:instance:*', 'org.create:instance:*']));

    renderPage();

    await waitFor(() => expect(screen.getByText(/instance authority required/i)).toBeInTheDocument());

    expect(screen.queryByRole('button', { name: /make instance admin/i })).not.toBeInTheDocument();
  });

  it('lists administrators, not every account', async () => {
    server.use(capabilities('instance_admin', ['admin.users:instance:*']));

    renderPage();

    await waitFor(() => expect(screen.getByText('dev@vyzorix.local')).toBeInTheDocument());
    expect(screen.queryByText('plain@vyzorix.local')).not.toBeInTheDocument();
  });

  it('resolves a user by email and display name before granting', async () => {
    server.use(capabilities('instance_admin', ['admin.users:instance:*']));

    renderPage();

    await waitFor(() => expect(screen.getByLabelText(/account email/i)).toBeInTheDocument());

    fireEvent.change(screen.getByLabelText(/account email/i), { target: { value: 'plain@vyzorix.local' } });
    fireEvent.change(screen.getByLabelText(/account display name/i), { target: { value: 'Plain' } });

    await waitFor(() => expect(screen.getByRole('button', { name: /^grant authority$/i })).toBeEnabled());
  });

  it('shows the server message verbatim when nothing matches', async () => {
    server.use(capabilities('instance_admin', ['admin.users:instance:*']));

    renderPage();

    await waitFor(() => expect(screen.getByLabelText(/account email/i)).toBeInTheDocument());

    fireEvent.change(screen.getByLabelText(/account email/i), { target: { value: 'nobody@vyzorix.local' } });
    fireEvent.change(screen.getByLabelText(/account display name/i), { target: { value: 'Nobody' } });

    await waitFor(() =>
      expect(screen.getByText(/no verified account matches that email and name/i)).toBeInTheDocument(),
    );
  });
});
