const spec = require("fs").existsSync("apps/api/swag/openapi3.json")
        ? "apps/api/swag/openapi3.json"
        : "../../apps/api/swag/openapi3.json";

module.exports = {
        // Axios function objects (used by orchestration hooks + restClient transport)
        sdk: {
                input: spec,
                output: {
                        target: "packages/API_Client/src/generated",
                        mode: "tags-split",
                        client: "axios",
                        override: {
                                mutator: {
                                        path: "packages/API_Client/src/generated/rest-bridge.ts",
                                        name: "customAxios",
                                },
                                npmPackage: "@vyzorix/api-client",
                        },
                },
        },
        // TanStack Query hooks (replaces hand-written hooks in apps/VyzoriX_web/src/hooks/)
        // Output goes to the web app directly — the organize_query_hooks.py script
        // renames the generic tag files to explicit Vyzorix-domain filenames.
        vyzorixRQ: {
                input: spec,
                output: {
                        target: "apps/VyzoriX_web/src/generated-rq",
                        // orval detects the React Query major from the package.json it
                        // reads; the workspace root declares none, so point it at the web
                        // app's so it emits React Query v5 signatures (4-arg onSuccess).
                        packageJson: "apps/VyzoriX_web/package.json",
                        // Wire DTO types come from the api-client spec schema module, not a
                        // the domain barrel (the root barrel is domain types).
                        schemas: "packages/API_Client/src/generated/schemas",
                        mode: "tags-split",
                        client: "react-query",
                        override: {
                                mutator: {
                                        path: "packages/API_Client/src/generated/rest-bridge.ts",
                                        name: "customAxios",
                                },
                                // The bridge returns the response body (not the AxiosResponse
                                // envelope), so generated hooks are typed against the body shape.
                                fetch: {
                                        includeHttpResponseReturnType: false,
                                },
                                // Automatic cache invalidation: each mutating operation
                                // invalidates the query operations in its tag, so mutations
                                // refetch related queries without hand-written
                                // invalidateQueries() calls (VYZORIX_FRONTEND_ARCHITECTURE §1).
                                query: {
                                        version: 5,
                                        useInvalidate: true,
                                        shouldExportQueryKey: true,
                                        // Prefix every generated query key with the active
                                        // organization id, so generated invalidation matches
                                        // the org-scoped keys the hand-written hooks use.
                                        queryKey: {
                                                path: "apps/VyzoriX_web/src/generated-rq/query-key-mutator.ts",
                                                name: "organizationScopedQueryKey",
                                                default: true,
                                        },
                                        mutationInvalidates: [
				{ onMutations: ['deleteAdminApiKeysKeyId', 'deleteAdminClientsClientId', 'patchAdminClientsClientId', 'postAdminClientsClientIdRotateKey', 'postInstanceUsersIdDisable', 'postInstanceUsersIdEnable', 'deleteInstanceUsersId', 'deleteAuthAdminUsersIdSessions', 'deleteAuthAdminUsersIdSessionsSessionId', 'postInstanceLockoutUnlockUserId'], invalidates: [{ query: 'getAdminApiKeys' }, { query: 'getAdminApiKeysStats' }, { query: 'getAdminClients' }, { query: 'getAdminSupportBundle' }, { query: 'getAuthAdminUsers' }, { query: 'getAuthAdminUsersStats' }, { query: 'getAuthSessions' }, { query: 'getAuthLockoutStatus' }] },
				{ onMutations: ['postAlertsRules', 'deleteAlertsRulesId', 'patchAlertsRulesId', 'postAlertsRulesIdEvaluate'], invalidates: [{ query: 'getAlertsRules' }] },
				{ onMutations: ['postAnnotations', 'deleteAnnotationsId', 'patchAnnotationsId'], invalidates: [{ query: 'getAnnotations' }] },
				{ onMutations: ['postAuthApiKeys', 'deleteAuthApiKeysKeyId', 'deleteAuthApiKeysKeyIdPermanent', 'patchAuthApiKeysKeyId', 'postAuthApiKeysKeyIdRotate'], invalidates: [{ query: 'getAuthApiKeys' }] },
				{ onMutations: ['postInstanceLockoutUnlockUserId', 'putInstanceUsersIdInstanceRole', 'postInstanceAdmins', 'postAuthCancelVerification', 'postAuthForgotPassword', 'postAuthLogin', 'postAuthLoginTokens', 'postAuthLogout', 'postAuthOrganizationsSelect', 'postAuthRefresh', 'postAuthRegister', 'postAuthResendPasswordReset', 'postAuthResendVerification', 'postAuthResetPassword', 'postAuthVerifyEmail'], invalidates: [{ query: 'getMeCapabilities' }, { query: 'getInstanceAdmins' }, { query: 'getAuthLockoutStatus' }, { query: 'getAuthMe' }, { query: 'getAuthOrganizations' }, { query: 'getAuthPollVerification' }, { query: 'getAuthResendVerification' }, { query: 'getAuthVerifyEmail' }] },
				{ onMutations: ['postChannelsSubscribe', 'postChannelsUnsubscribe'], invalidates: [{ query: 'getChannelsStatus' }] },
				{ onMutations: ['postAuthClientCredentials', 'deleteAuthClientCredentialsClientId', 'patchAuthClientCredentialsClientId', 'postAuthClientCredentialsClientIdRotateSecret'], invalidates: [{ query: 'getAuthClientCredentials' }] },
				{ onMutations: ['postNotificationsContactPoints', 'deleteNotificationsContactPointsId', 'patchNotificationsContactPointsId', 'postNotificationsContactPointsIdTest'], invalidates: [{ query: 'getNotificationsContactPoints' }] },
				{ onMutations: ['postDevicesImeiCommandConfirm', 'deleteDeviceImei', 'postDeviceImeiDisconnect', 'patchDeviceImeiFcmToken', 'deleteDevicesImei', 'patchDevicesImeiSettings', 'patchDevicesImeiSettingsThresholds', 'putDevicesImeiTags', 'postDevicesImeiTagsTag', 'deleteDevicesImeiTagsTag', 'postOrganizationsIdDevicesImeiTransfer'], invalidates: [{ query: 'getDashboardDevices' }, { query: 'getDashboardDevicesUser' }, { query: 'getDashboardEventsRecent' }, { query: 'getDeviceCount' }, { query: 'getDevices' }] },
				{ onMutations: ['postDeviceImeiCommand', 'postDeviceImeiCommandDispatchIdResult', 'deleteCommandDispatchId', 'postCommandDispatchIdRetry'], invalidates: [{ query: 'getDevices' }, { query: 'getDashboardDevices' }, { query: 'getDashboardStats' }] },
				{ onMutations: ['postDeviceInbox', 'patchDeviceInboxImei', 'postDeviceInboxImeiAck', 'postDeviceInboxImeiResend'], invalidates: [{ query: 'getDeviceInbox' }] },
				{ onMutations: ['postInvitations', 'deleteInvitationsId', 'postInviteTokenAccept', 'postInviteTokenReject'], invalidates: [{ query: 'getInvitations' }, { query: 'getMeInvitations' }] },
				{ onMutations: ['postAuthMfaDisable', 'postAuthMfaEnroll', 'postAuthMfaRegenerateBackupCodes', 'postAuthMfaVerify', 'postAuthMfaVerifyBackup', 'postAuthMfaVerifySetup'], invalidates: [{ query: 'getAuthMfaStatus' }] },
				{ onMutations: ['postOrganizations', 'deleteOrganizationsId', 'patchOrganizationsId', 'patchOrganizationsIdSettings', 'patchOrganizationsIdSettingsThresholds', 'deleteOrganizationsIdMembersMemberId', 'patchOrganizationsIdMembersMemberIdRole', 'postOrganizationsIdMembersMemberIdSuspend', 'postOrganizationsIdMembersMemberIdReinstate', 'postOrganizationsIdMembersMemberIdTransfer', 'postOrganizationsIdPause', 'postOrganizationsIdResume', 'postOrganizationsIdLeave'], invalidates: [{ query: 'getOrganizations' }, { query: 'getAuthAdminUsers' }, { query: 'getAuthAdminUsersStats' }] },
                                { onMutations: ['postOrganizationsIdElevations', 'deleteOrganizationsIdElevationsElevationId'], invalidates: [{ query: 'getMeCapabilities' }, { query: 'getOrganizations' }] },
				{ onMutations: ['postServiceAccounts', 'patchServiceAccountsId', 'deleteServiceAccountsId', 'postServiceAccountsIdTokens', 'patchServiceAccountsIdTokensToken', 'deleteServiceAccountsIdTokensToken', 'postServiceAccountsIdTokensTokenRotate'], invalidates: [{ query: 'getServiceAccounts' }] },
				{ onMutations: ['deleteAuthSessions', 'postAuthSessionsRevokeAll', 'deleteAuthSessionsId'], invalidates: [{ query: 'getAuthSessions' }, { query: 'getAuthSessionsConcurrent' }] },
				{ onMutations: ['patchAuthMe', 'patchMeNotifications', 'postAuthMeAvatar', 'postMeNotificationsWebhookRotate', 'postMeNotificationsWebhookTest', 'patchMePreferences', 'patchMeSettings', 'patchMeThresholds', 'postAuthMeNotificationsHistoryRead', 'postAuthMeNotificationsPushSubscribe', 'postAuthMeNotificationsPushUnsubscribe'], invalidates: [{ query: 'getMeNotifications' }, { query: 'getMePreferences' }, { query: 'getMeSettings' }, { query: 'getMeThresholds' }, { query: 'getAuthMe' }, { query: 'getAuthMeProfileSummary' }, { query: 'getAuthMeNotificationsHistory' }] },
				{ onMutations: ['deleteTelemetryCleanup'], invalidates: [{ query: 'getTelemetryHistory' }, { query: 'getTelemetryHistoryExport' }] },
				{ onMutations: ['postDownloadProgress'], invalidates: [{ query: 'getChangelog' }, { query: 'getCheckUpdate' }, { query: 'getVersion' }] },
				                                { onMutations: ['postUpdatesDeviceStatus', 'postUpdatesHistoryPushIdCancel', 'postUpdatesPush', 'postUpdatesSync'], invalidates: [{ query: 'getUpdatesChangelog' }, { query: 'getUpdatesExport' }, { query: 'getUpdatesHistory' }, { query: 'getUpdatesStatus' }, { query: 'getUpdatesSyncStatus' }, { query: 'getUpdatesVersions' }] },
				                                // Deploy: setting or removing a secret, and minting or revoking a
				                                // credential, all change what the device will run, so they invalidate the
				                                // deploy view rather than the device list.
				                                                                                             { onMutations: ['postDeployImeiSecretsApp', 'deleteDeployImeiSecretsAppKey', 'postDeployImeiCredentials', 'deleteDeployImeiCredentialsId'], invalidates: [{ query: 'getDeploy' }] },
                                                             // Provisioning: every write changes repository rows, resource rows,
                                                             // jobs, or the org-level counts, so the whole provisioning surface is
                                                             // refetched. Keys that need a path param cannot be named here (orval
                                                             // would call them with no arguments); the hand-written hooks in
                                                             // hooks/provisioning invalidate those by prefix instead.
                                                             { onMutations: ['postProvisioningConnections', 'patchProvisioningConnectionsId', 'deleteProvisioningConnectionsId', 'postProvisioningConnectionsIdCheck', 'postProvisioningRepositories', 'patchProvisioningRepositoriesId', 'deleteProvisioningRepositoriesId', 'postProvisioningRepositoriesIdSync', 'postProvisioningRepositoriesIdResourcesResourceIdSync', 'postProvisioningRepositoriesIdResourcesResourceIdPush', 'deleteProvisioningEvents'], invalidates: [{ query: 'getProvisioningConnections' }, { query: 'getProvisioningRepositories' }, { query: 'getProvisioningEvents' }, { query: 'getProvisioningInstance' }] },
                                        ],
                                },
                        },
                },
        },
};
