import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, within } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { ApiKeysPage } from '@/ui/pages/developer/api-keys-page';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { resetApiKeyFixtures } from '@/test/msw/vyzor-msw-handlers-apikeys';

setupIntegrationTest();
const theme = getThemeById('dark');

beforeEach(() => {
  resetApiKeyFixtures();
});

function renderPage(tab: 'keys' | 'usage' = 'keys') {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={theme}>
        <ApiKeysPage tab={tab} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('ApiKeysPage', () => {
  it('lists keys with their scope and status', async () => {
    renderPage();

    expect(await screen.findByText('Production Key')).toBeInTheDocument();
    expect(screen.getByText('Read Only Key')).toBeInTheDocument();
    expect(screen.getByText('Admin')).toBeInTheDocument();
    expect(screen.getByText('Read')).toBeInTheDocument();
  });

  it('shows the full secret once after creating a key', async () => {
    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Create key' }));
    const dialog = await screen.findByRole('dialog');
    fireEvent.change(within(dialog).getByLabelText(/Name/), { target: { value: 'CI key' } });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Create key' }));

    expect(await screen.findByDisplayValue(/vxyz_secret_/)).toBeInTheDocument();
    expect(screen.getByText(/shown once/i)).toBeInTheDocument();
  });

  it('renames a key from the row menu', async () => {
    renderPage();

    fireEvent.click(await screen.findByLabelText('Actions for Production Key'));
    fireEvent.click(await screen.findByText('Rename'));
    const dialog = await screen.findByRole('dialog', { name: 'Rename API key' });
    fireEvent.change(within(dialog).getByLabelText(/Name/), { target: { value: 'Renamed Key' } });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Save' }));

    expect(await screen.findByText('Renamed Key')).toBeInTheDocument();
  });

  it('deletes a key permanently from the row menu', async () => {
    renderPage();

    fireEvent.click(await screen.findByLabelText('Actions for Read Only Key'));
    fireEvent.click(await screen.findByText('Delete permanently'));
    const dialog = await screen.findByRole('dialog', { name: 'Delete key permanently' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }));

    await waitFor(() => expect(screen.queryByText('Read Only Key')).not.toBeInTheDocument());
  });

  it('explains the personal-key ceiling on the usage tab', () => {
    renderPage('usage');

    expect(screen.getByText(/A personal key carries no organisation/i)).toBeInTheDocument();
    expect(screen.getByText(/The key never widens what the owner may do/i)).toBeInTheDocument();
  });
});
