import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { authContext } from '@vyzorix/api-client';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { resetPermissionsStore } from '../msw/vyzor-msw-handlers-permissions';
import {
  TEST_ADMIN_ID,
  TEST_ORG_ID,
} from '../fixtures/permissions-fixtures';
import { useAuthStore } from '@/stores';
import { MembersTab } from '@/ui/pages/permissions/members-tab';
import { pageTabs, appNav } from '@/ui/components/layout/app-nav';

const { server } = setupIntegrationTest();

const ADMIN_GRANTS = [
  'members.read:org:*',
  'members.write:org:*',
  'members.delete:org:*',
  'audit.read:org:*',
  'device.read:devices:*',
];

function capabilitiesHandler(grants: string[] = ADMIN_GRANTS) {
  return http.get(/me\/capabilities/, () =>
    HttpResponse.json({ personal: [], instance: [], org: grants, instance_role: 'none' }),
  );
}

function seedAdmin(role = 'super_admin') {
  authContext.setFromMeResponse({
    id: TEST_ADMIN_ID,
    email: 'oscar@acme.io',
    name: 'Oscar Porter',
    organizations: [{ id: TEST_ORG_ID, name: 'Acme', role }],
    selected_organization: { id: TEST_ORG_ID, name: 'Acme', role },
  });
  useAuthStore.setState({
    isAuthenticated: true,
    organizationId: TEST_ORG_ID,
    user: {
      id: TEST_ADMIN_ID,
      name: 'Oscar Porter',
      email: 'oscar@acme.io',
      needs_organization: false,
      organizations: [{ id: TEST_ORG_ID, name: 'Acme', role }],
    },
  } as never);
}

function renderWithProviders(ui: React.ReactNode) {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>{ui}</ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetPermissionsStore();
  seedAdmin();
});

describe('permissions page registry', () => {
  it('has only the Members tab', () => {
    expect(pageTabs['/permissions']?.map((tab) => tab.id)).toEqual(['members']);
  });

  it('points the permissions nav item at the members page', () => {
    const permissions = appNav.flatMap((section) => section.items).find((item) => item.id === 'permissions');
    expect(permissions?.url).toBe('/permissions');
    expect(permissions?.children).toBeUndefined();
    expect(permissions?.requires).toEqual(['members.read']);
  });
});

describe('MembersTab', () => {
  it('renders members, suspended state and stats', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);

    expect(await screen.findByText('Sam Okafor')).toBeInTheDocument();
    expect(screen.getByText('Oscar Porter')).toBeInTheDocument();
    expect(screen.getByText('Dana Feld')).toBeInTheDocument();
    expect(screen.getAllByText('Suspended').length).toBeGreaterThan(0);
    expect(screen.getByText('Without MFA')).toBeInTheDocument();
    expect(screen.getByText('Pending invites')).toBeInTheDocument();
  });

  it('keeps only name, role, status and change role in the row', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);
    const sam = await screen.findByText('Sam Okafor');
    const row = sam.closest('tr');
    expect(row).not.toBeNull();

    expect(within(row!).getByRole('button', { name: 'Change role' })).toBeInTheDocument();
    expect(within(row!).queryByRole('button', { name: 'Suspend' })).not.toBeInTheDocument();
    expect(within(row!).queryByRole('button', { name: 'Remove' })).not.toBeInTheDocument();
    expect(screen.queryByRole('columnheader', { name: 'MFA' })).not.toBeInTheDocument();
    expect(screen.queryByRole('columnheader', { name: 'Last login' })).not.toBeInTheDocument();
  });

  it('shows MFA status and last login in the row details menu', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);
    const sam = await screen.findByText('Sam Okafor');
    const row = sam.closest('tr');

    fireEvent.click(within(row!).getByRole('button', { name: 'Details for Sam Okafor' }));

    const mfa = await screen.findByRole('menuitem', { name: /MFA/ });
    expect(mfa).toHaveTextContent('On');
    expect(screen.getByRole('menuitem', { name: /Last login/ })).toBeInTheDocument();
  });

  it('lets an admin inspect the permissions a member can grant', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);
    const oscar = await screen.findByText('Oscar Porter');
    const row = oscar.closest('tr');

    fireEvent.click(within(row!).getByRole('button', { name: 'Details for Oscar Porter' }));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'View permissions' }));

    expect(
      await screen.findByRole('dialog', { name: 'Permissions Oscar Porter can grant' }),
    ).toBeInTheDocument();
    expect(await screen.findByText('Open a device terminal')).toBeInTheDocument();
    expect(screen.getByText('Devices')).toBeInTheDocument();
    expect(screen.queryByText('devices:*')).not.toBeInTheDocument();
  });

  it('filters by status and by search', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);
    await screen.findByText('Sam Okafor');

    const statusGroup = screen.getByRole('radiogroup', { name: 'Status' });
    fireEvent.click(within(statusGroup).getByRole('radio', { name: 'Suspended' }));
    expect(screen.queryByText('Sam Okafor')).not.toBeInTheDocument();
    expect(screen.getByText('Dana Feld')).toBeInTheDocument();

    fireEvent.click(within(statusGroup).getByRole('radio', { name: 'All' }));
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'oscar' } });
    await waitFor(() => expect(screen.queryByText('Dana Feld')).not.toBeInTheDocument());
    expect(screen.getByText('Oscar Porter')).toBeInTheDocument();
  });

  it('disables member actions on the caller and on equal-or-higher roles', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);
    await screen.findByText('Sam Okafor');

    const buttons = screen.getAllByRole('button', { name: 'Change role' });
    expect(buttons[0]).toBeDisabled();
    expect(buttons[1]).not.toBeDisabled();
  });

  it('opens the change-role dialog for a manageable member', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);
    await screen.findByText('Sam Okafor');

    fireEvent.click(screen.getAllByRole('button', { name: 'Change role' })[1]!);
    expect(await screen.findByRole('dialog', { name: 'Change role' })).toBeInTheDocument();
    expect(screen.getByText('The new role takes effect immediately.')).toBeInTheDocument();
  });

  it('hides the invite action without members.write', async () => {
    server.use(capabilitiesHandler(['members.read:org:*', 'audit.read:org:*']));
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);
    await screen.findByText('Sam Okafor');
    expect(screen.queryByRole('button', { name: 'Invite member' })).not.toBeInTheDocument();
  });
});
