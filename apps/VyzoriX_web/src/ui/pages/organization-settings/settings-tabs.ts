export const SETTINGS_TABS = [
  { value: 'preferences', label: 'Preferences' },
  { value: 'capabilities', label: 'Capabilities' },
  { value: 'membership', label: 'Membership' },
  { value: 'retention', label: 'Retention' },
  { value: 'notifications', label: 'Notifications' },
] as const;

export type SettingsTab = (typeof SETTINGS_TABS)[number]['value'];

export const BUILT_SETTINGS_TABS: ReadonlySet<SettingsTab> = new Set<SettingsTab>([
  'preferences',
  'capabilities',
  'membership',
  'retention',
  'notifications',
]);

export function isSettingsTab(value: unknown): value is SettingsTab {
  return typeof value === 'string' && SETTINGS_TABS.some((tab) => tab.value === value);
}

export function placeholderFor(_tab: SettingsTab): string {
  return 'This group is not built yet.';
}
