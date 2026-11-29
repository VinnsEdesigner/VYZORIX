import { describe, it, expect, beforeEach, vi } from 'vitest';
import { render, screen, act } from '@testing-library/react';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { useConnectivityStore } from '@/stores/connectivity-store';
import { OfflineBanner } from '@/ui/components/connectivity/offline-banner';

function renderBanner() {
  return render(
    <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
      <OfflineBanner />
    </ThemeContext.Provider>,
  );
}

function setState(partial: Record<string, unknown>) {
  act(() => useConnectivityStore.setState(partial));
}

describe('OfflineBanner', () => {
  beforeEach(() => {
    useConnectivityStore.setState({
      isOnline: true,
      checked: true,
      wasOnline: true,
      lastChecked: Date.now(),
      queueSize: 0,
      queuedRequests: [],
      isChecking: false,
      isFlushing: false,
      checkConnectivity: vi.fn(async () => false),
      flushQueue: vi.fn(async () => {}),
      clearQueue: vi.fn(),
    });
  });

  it('shows nothing while the connection is fine', () => {
    renderBanner();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('stays silent until connectivity has actually been checked', () => {
    setState({ checked: false, isOnline: false });
    renderBanner();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();

    setState({ checked: true });
    expect(screen.getByText('No network — you are offline')).toBeInTheDocument();
  });

  it('explains the outage and offers a retry when offline', () => {
    renderBanner();
    setState({ isOnline: false });

    expect(screen.getByText('No network — you are offline')).toBeInTheDocument();
    expect(screen.getByText(/Check your network connection, then retry/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /retry now/i })).toBeInTheDocument();
  });

  it('names the queued work so a person knows it is not lost', () => {
    renderBanner();
    setState({ isOnline: false, queueSize: 3 });

    expect(screen.getByText(/3 changes are waiting/)).toBeInTheDocument();
  });

  it('confirms the recovery instead of silently vanishing', () => {
    renderBanner();
    setState({ isOnline: false });
    expect(screen.getByText('No network — you are offline')).toBeInTheDocument();

    setState({ isOnline: true });

    expect(screen.getByText('Back online')).toBeInTheDocument();
    expect(useConnectivityStore.getState().flushQueue).toHaveBeenCalled();
  });

  it('lets a person dismiss the banner without changing connectivity', () => {
    renderBanner();
    setState({ isOnline: false });

    act(() => screen.getByRole('button', { name: /dismiss/i }).click());

    expect(screen.queryByText('No network — you are offline')).not.toBeInTheDocument();
    expect(useConnectivityStore.getState().isOnline).toBe(false);
  });
});
