import { describe, it, expect } from 'vitest';
import {
  BUILT_SETTINGS_TABS,
  SETTINGS_TABS,
  isSettingsTab,
} from '@/ui/pages/organization-settings/settings-tabs';

describe('organisation settings tabs', () => {
  it('declares the five groups from the contract, in order', () => {
    expect(SETTINGS_TABS.map((tab) => tab.value)).toEqual([
      'preferences',
      'capabilities',
      'membership',
      'retention',
      'notifications',
    ]);
  });

  it('marks every declared tab as built, so no placeholder is reachable', () => {
    for (const tab of SETTINGS_TABS) {
      expect(BUILT_SETTINGS_TABS.has(tab.value)).toBe(true);
    }
  });

  it('gives every tab a human label', () => {
    for (const tab of SETTINGS_TABS) {
      expect(tab.label.length).toBeGreaterThan(0);
    }
  });

  it('guards unknown tab values', () => {
    expect(isSettingsTab('retention')).toBe(true);
    expect(isSettingsTab('nope')).toBe(false);
    expect(isSettingsTab(undefined)).toBe(false);
  });
});
