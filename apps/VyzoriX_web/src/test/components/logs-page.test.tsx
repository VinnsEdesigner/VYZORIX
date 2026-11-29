import { describe, it, expect } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { LogsPage } from '@/ui/pages/logs/logs-page';

setupIntegrationTest();

function renderPage(tab?: 'entries' | 'volume') {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <LogsPage tab={tab} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('LogsPage', () => {
  it('renders the personal activity the server returns', async () => {
    renderPage();

    await waitFor(() => expect(screen.getByText('Login success')).toBeInTheDocument());
    expect(screen.getByText('Deploy succeeded')).toBeInTheDocument();
    expect(screen.getByText('Deploy failed')).toBeInTheDocument();
  });

  it('labels each result with its own badge', async () => {
    renderPage();

    await waitFor(() => expect(screen.getByText('Deploy failed')).toBeInTheDocument());
    expect(screen.getAllByText('success').length).toBeGreaterThan(0);
    expect(screen.getByText('failure')).toBeInTheDocument();
  });

  it('expands a row to show its detail and actions', async () => {
    renderPage();

    await waitFor(() => expect(screen.getByText('Deploy succeeded')).toBeInTheDocument());

    screen.getByRole('button', { name: /deploy succeeded/i }).click();

    await waitFor(() => expect(screen.getByText('Copy JSON')).toBeInTheDocument());
    expect(screen.getByText('Filter by this action')).toBeInTheDocument();
    expect(screen.getByText('trace-1')).toBeInTheDocument();
  });

  it('filters to a single action when the row asks for it', async () => {
    renderPage();

    await waitFor(() => expect(screen.getByText('Deploy failed')).toBeInTheDocument());

    screen.getByRole('button', { name: /deploy failed/i }).click();
    await waitFor(() => expect(screen.getByText('Filter by this action')).toBeInTheDocument());
    screen.getByText('Filter by this action').click();

    await waitFor(() => expect(screen.queryByText('Login success')).not.toBeInTheDocument());
    expect(screen.queryByText('Deploy succeeded')).not.toBeInTheDocument();
  });

  it('offers the organisation scope only when an organisation is selected', async () => {
    renderPage();

    await waitFor(() => expect(screen.getByText('Login success')).toBeInTheDocument());

    const orgTab = screen.getByRole('tab', { name: /organisation/i });
    expect(orgTab).toBeDisabled();
    expect(screen.getByText(/select an organisation to read its log/i)).toBeInTheDocument();
  });

  it('renders the volume view when the volume tab is selected', async () => {
    renderPage('volume');

    await waitFor(() => expect(screen.getByText('Peak bucket')).toBeInTheDocument());
    expect(screen.getByText('Split by')).toBeInTheDocument();
    expect(screen.getByText('Top result')).toBeInTheDocument();
    expect(screen.queryByText(/Reading the activity volume/)).not.toBeInTheDocument();
  });

  it('does not render the entries table on the volume tab', async () => {
    renderPage('volume');

    await waitFor(() => expect(screen.getByText('Split by')).toBeInTheDocument());
    expect(screen.queryByRole('button', { name: /deploy succeeded/i })).not.toBeInTheDocument();
    expect(screen.queryByText('End of the log')).not.toBeInTheDocument();
  });

  it('renders the entries table on the entries tab', async () => {
    renderPage('entries');

    await waitFor(() => expect(screen.getByText('Login success')).toBeInTheDocument());
    expect(screen.queryByText('Split by')).not.toBeInTheDocument();
  });

  it('defaults to the entries tab when no tab is given', async () => {
    renderPage();

    await waitFor(() => expect(screen.getByText('Login success')).toBeInTheDocument());
    expect(screen.queryByText('Split by')).not.toBeInTheDocument();
  });
});
