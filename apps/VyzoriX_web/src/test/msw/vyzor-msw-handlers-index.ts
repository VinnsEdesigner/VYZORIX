import type { HttpHandler } from 'msw';
import { createAuthHandlers } from './vyzor-msw-handlers-auth';
import { createDevicesHandlers } from './vyzor-msw-handlers-devices';
import { createUpdatesHandlers } from './vyzor-msw-handlers-updates';
import { createSettingsHandlers } from './vyzor-msw-handlers-settings';
import { createCommandsHandlers } from './vyzor-msw-handlers-commands';
import { createDiagnosticsHandlers } from './vyzor-msw-handlers-diagnostics';
import { createLogsHandlers } from './vyzor-msw-handlers-logs';
import { createActivityLogHandlers } from './vyzor-msw-handlers-activity-log';
import { createRegistrationHandlers } from './vyzor-msw-handlers-registration';
import { createGraphQLHandlers } from './vyzor-msw-handlers-graphql';
import { createConnectivityHandlers } from './vyzor-msw-handlers-connectivity';
import { createApiKeysHandlers } from './vyzor-msw-handlers-apikeys';
import { createAdminApiKeysHandlers } from './vyzor-msw-handlers-admin-apikeys';
import { createProvisioningHandlers } from './vyzor-msw-handlers-provisioning';
import { createPermissionsHandlers } from './vyzor-msw-handlers-permissions';
import { createInstanceHandlers } from './vyzor-msw-handlers-instance';

export function createVyzorHandlers(): HttpHandler[] {
  return [
    ...createAuthHandlers(),
    ...createDevicesHandlers(),
    ...createUpdatesHandlers(),
    ...createSettingsHandlers(),
    ...createCommandsHandlers(),
    ...createDiagnosticsHandlers(),
    ...createLogsHandlers(),
    ...createActivityLogHandlers(),
    ...createRegistrationHandlers(),
    ...createGraphQLHandlers(),
    ...createConnectivityHandlers(),
    ...createApiKeysHandlers(),
    ...createAdminApiKeysHandlers(),
    ...createProvisioningHandlers(),
    ...createPermissionsHandlers(),
    ...createInstanceHandlers(),
  ];
}
