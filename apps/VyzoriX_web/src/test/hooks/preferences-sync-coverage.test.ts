import { describe, it, expect } from 'vitest';
import { PREFERENCE_DEFAULTS } from '@/stores/preferences-store';
import { SERVER_KEY } from '@/hooks/preferences/use-preferences-sync';

describe('preference sync coverage', () => {
  it('syncs every preference the store defines', () => {
    const storeKeys = Object.keys(PREFERENCE_DEFAULTS).sort();
    const syncedKeys = Object.keys(SERVER_KEY).sort();

    expect(syncedKeys).toEqual(storeKeys);
  });

  it('maps every key to a distinct snake_case server key', () => {
    const serverKeys = Object.values(SERVER_KEY);

    expect(new Set(serverKeys).size).toBe(serverKeys.length);
    for (const key of serverKeys) {
      expect(key).toMatch(/^[a-z][a-z0-9_]*$/);
    }
  });
});
