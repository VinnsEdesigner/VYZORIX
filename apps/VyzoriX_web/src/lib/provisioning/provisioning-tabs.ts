import type { IconName } from '@vyzorix/ui';

export interface ProvisioningTabDef {
  id: ProvisioningTabId;
  text: string;
  icon: IconName;

  subTitle: string;
}

export const PROVISIONING_TAB_IDS = [
  'overview',
  'providers',
  'sources',
  'code',
  'credentials',
  'resources',
  'activity',
  'scheduler',
  'getting-started',
] as const;

export type ProvisioningTabId = (typeof PROVISIONING_TAB_IDS)[number];

export const PROVISIONING_TABS: readonly ProvisioningTabDef[] = [
  {
    id: 'overview',
    text: 'Overview',
    icon: 'gauge',
    subTitle: 'The applications running inside your device containers, and what changed recently',
  },
  {
    id: 'providers',
    text: 'Providers',
    icon: 'globe',
    subTitle: 'The git host your app installs are kept on, and how VYZORIX is authorised to read it',
  },
  {
    id: 'sources',
    text: 'Sources',
    icon: 'folder',
    subTitle: 'One git repository that installs applications into your device containers',
  },
  {
    id: 'code',
    text: 'Code',
    icon: 'code',
    subTitle: 'Read the repository, and edit the file that installs an app on a device',
  },
  {
    id: 'credentials',
    text: 'Credentials',
    icon: 'key',
    subTitle: 'Git tokens that let a source read the repository your app installs live in',
  },
  {
    id: 'resources',
    text: 'Resources',
    icon: 'box',
    subTitle: 'Every application install a source owns, and whether the device is actually running it',
  },
  {
    id: 'activity',
    text: 'Activity',
    icon: 'activity',
    subTitle: 'Who installed or changed an app, and whether it was a person or a machine',
  },
  {
    id: 'scheduler',
    text: 'Scheduler',
    icon: 'calendar-clock',
    subTitle: 'When a source checks the repository for app changes, and what is due next',
  },
  {
    id: 'getting-started',
    text: 'Get started',
    icon: 'book-open',
    subTitle: '',
  },
];

export const PROVISIONING_PAGE_TABS = PROVISIONING_TABS.map((tab) => ({ id: tab.id, text: tab.text }));

export const DEFAULT_PROVISIONING_TAB: ProvisioningTabId = 'overview';

export function isProvisioningTab(value: string | undefined): value is ProvisioningTabId {
  return value !== undefined && (PROVISIONING_TAB_IDS as readonly string[]).includes(value);
}

export function resolveProvisioningTab(value: string | undefined): ProvisioningTabDef {
  const id = isProvisioningTab(value) ? value : DEFAULT_PROVISIONING_TAB;

  return PROVISIONING_TABS.find((tab) => tab.id === id) ?? PROVISIONING_TABS[0]!;
}
