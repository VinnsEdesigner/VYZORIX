package permission

// Resource is the noun a permission acts on. A permission is a resource at a
// level (read, write or delete) on a scope (organisation, device, …).
type Resource string

// Level is the access a grant gives on a resource.
type Level string

const (
	LevelRead   Level = "read"
	LevelWrite  Level = "write"
	LevelDelete Level = "delete"
)

const (
	ResourceDevices              Resource = "devices"
	ResourceDevicesAssignment    Resource = "devices.assignment"
	ResourceDevicesCommands      Resource = "devices.commands"
	ResourceDevicesShell         Resource = "devices.shell"
	ResourceDevicesUSB           Resource = "devices.usb"
	ResourceDevicesTelemetry     Resource = "devices.telemetry"
	ResourceDevicesDiagnostics   Resource = "devices.diagnostics"
	ResourceDevicesLogs          Resource = "devices.logs"
	ResourceDevicesNotifications Resource = "devices.notifications"
	ResourceHostedApps           Resource = "hosted_apps"
	ResourceAlerts               Resource = "alerts"
	ResourceServiceAccounts      Resource = "service_accounts"
	ResourceAnnotations          Resource = "annotations"
	ResourceProvisioning         Resource = "provisioning"
	ResourceUpdates              Resource = "updates"
	ResourceMembers              Resource = "members"
	ResourceAudit                Resource = "audit"
	ResourceSettings             Resource = "settings"
	ResourceInstance             Resource = "instance"
)

const (
	ActionDevicesRead                Action = "devices.read"
	ActionDevicesWrite               Action = "devices.write"
	ActionDevicesDelete              Action = "devices.delete"
	ActionDevicesAssignmentRead      Action = "devices.assignment.read"
	ActionDevicesAssignmentWrite     Action = "devices.assignment.write"
	ActionDevicesAssignmentDelete    Action = "devices.assignment.delete"
	ActionDevicesCommandsRead        Action = "devices.commands.read"
	ActionDevicesCommandsWrite       Action = "devices.commands.write"
	ActionDevicesCommandsDelete      Action = "devices.commands.delete"
	ActionDevicesShellRead           Action = "devices.shell.read"
	ActionDevicesShellWrite          Action = "devices.shell.write"
	ActionDevicesShellDelete         Action = "devices.shell.delete"
	ActionDevicesUSBRead             Action = "devices.usb.read"
	ActionDevicesUSBWrite            Action = "devices.usb.write"
	ActionDevicesUSBDelete           Action = "devices.usb.delete"
	ActionDevicesTelemetryRead       Action = "devices.telemetry.read"
	ActionDevicesTelemetryWrite      Action = "devices.telemetry.write"
	ActionDevicesTelemetryDelete     Action = "devices.telemetry.delete"
	ActionDevicesDiagnosticsRead     Action = "devices.diagnostics.read"
	ActionDevicesDiagnosticsWrite    Action = "devices.diagnostics.write"
	ActionDevicesDiagnosticsDelete   Action = "devices.diagnostics.delete"
	ActionDevicesLogsRead            Action = "devices.logs.read"
	ActionDevicesLogsWrite           Action = "devices.logs.write"
	ActionDevicesLogsDelete          Action = "devices.logs.delete"
	ActionDevicesNotificationsRead   Action = "devices.notifications.read"
	ActionDevicesNotificationsWrite  Action = "devices.notifications.write"
	ActionDevicesNotificationsDelete Action = "devices.notifications.delete"
	ActionHostedAppsRead             Action = "hosted_apps.read"
	ActionAlertsRead                 Action = "alerts.read"
	ActionAlertsWrite                Action = "alerts.write"
	ActionAlertsDelete               Action = "alerts.delete"
	ActionServiceAccountsRead        Action = "service_accounts.read"
	ActionServiceAccountsWrite       Action = "service_accounts.write"
	ActionServiceAccountsDelete      Action = "service_accounts.delete"
	ActionAnnotationsRead            Action = "annotations.read"
	ActionAnnotationsWrite           Action = "annotations.write"
	ActionAnnotationsDelete          Action = "annotations.delete"
	ActionProvisioningRead           Action = "provisioning.read"
	ActionProvisioningWrite          Action = "provisioning.write"
	ActionProvisioningDelete         Action = "provisioning.delete"
	ActionUpdatesRead                Action = "updates.read"
	ActionUpdatesWrite               Action = "updates.write"
	ActionUpdatesDelete              Action = "updates.delete"
	ActionMembersRead                Action = "members.read"
	ActionMembersWrite               Action = "members.write"
	ActionMembersDelete              Action = "members.delete"
	ActionAuditRead                  Action = "audit.read"
	ActionSettingsRead               Action = "settings.read"
	ActionSettingsWrite              Action = "settings.write"
	ActionSettingsDelete             Action = "settings.delete"
	ActionInstanceRead               Action = "instance.read"
	ActionInstanceWrite              Action = "instance.write"
	ActionInstanceDelete             Action = "instance.delete"
)

// ResourceSpec describes one resource row in the permission catalog.
type ResourceSpec struct {
	Resource Resource
	Scope    string
	Levels   []Level
}

var resourceSpecs = []ResourceSpec{
	{Resource: ResourceDevices, Scope: "devices", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceDevicesAssignment, Scope: "devices", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceDevicesCommands, Scope: "devices", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceDevicesShell, Scope: "devices", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceDevicesUSB, Scope: "devices", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceDevicesTelemetry, Scope: "telemetry", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceDevicesDiagnostics, Scope: "diagnostics", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceDevicesLogs, Scope: "devices", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceDevicesNotifications, Scope: "org", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceHostedApps, Scope: "devices", Levels: []Level{LevelRead}},
	{Resource: ResourceAlerts, Scope: "org", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceServiceAccounts, Scope: "org", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceAnnotations, Scope: "org", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceProvisioning, Scope: "org", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceUpdates, Scope: "updates", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceMembers, Scope: "org", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceAudit, Scope: "org", Levels: []Level{LevelRead}},
	{Resource: ResourceSettings, Scope: "org", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
	{Resource: ResourceInstance, Scope: "instance", Levels: []Level{LevelRead, LevelWrite, LevelDelete}},
}

// resourceScope maps a resource to the scope prefix its actions act on.
var resourceScope = map[Resource]string{
	ResourceDevices:              "devices",
	ResourceDevicesAssignment:    "devices",
	ResourceDevicesCommands:      "devices",
	ResourceDevicesShell:         "devices",
	ResourceDevicesUSB:           "devices",
	ResourceDevicesTelemetry:     "telemetry",
	ResourceDevicesDiagnostics:   "diagnostics",
	ResourceDevicesLogs:          "devices",
	ResourceDevicesNotifications: "org",
	ResourceHostedApps:           "devices",
	ResourceAlerts:               "org",
	ResourceServiceAccounts:      "org",
	ResourceAnnotations:          "org",
	ResourceProvisioning:         "org",
	ResourceUpdates:              "updates",
	ResourceMembers:              "org",
	ResourceAudit:                "org",
	ResourceSettings:             "org",
	ResourceInstance:             "instance",
}

// resourceByAction maps a canonical action string to its resource and level.
var resourceByAction = map[Action]struct {
	Resource Resource
	Level    Level
}{
	ActionDevicesRead:                {Resource: ResourceDevices, Level: LevelRead},
	ActionDevicesWrite:               {Resource: ResourceDevices, Level: LevelWrite},
	ActionDevicesDelete:              {Resource: ResourceDevices, Level: LevelDelete},
	ActionDevicesAssignmentRead:      {Resource: ResourceDevicesAssignment, Level: LevelRead},
	ActionDevicesAssignmentWrite:     {Resource: ResourceDevicesAssignment, Level: LevelWrite},
	ActionDevicesAssignmentDelete:    {Resource: ResourceDevicesAssignment, Level: LevelDelete},
	ActionDevicesCommandsRead:        {Resource: ResourceDevicesCommands, Level: LevelRead},
	ActionDevicesCommandsWrite:       {Resource: ResourceDevicesCommands, Level: LevelWrite},
	ActionDevicesCommandsDelete:      {Resource: ResourceDevicesCommands, Level: LevelDelete},
	ActionDevicesShellRead:           {Resource: ResourceDevicesShell, Level: LevelRead},
	ActionDevicesShellWrite:          {Resource: ResourceDevicesShell, Level: LevelWrite},
	ActionDevicesShellDelete:         {Resource: ResourceDevicesShell, Level: LevelDelete},
	ActionDevicesUSBRead:             {Resource: ResourceDevicesUSB, Level: LevelRead},
	ActionDevicesUSBWrite:            {Resource: ResourceDevicesUSB, Level: LevelWrite},
	ActionDevicesUSBDelete:           {Resource: ResourceDevicesUSB, Level: LevelDelete},
	ActionDevicesTelemetryRead:       {Resource: ResourceDevicesTelemetry, Level: LevelRead},
	ActionDevicesTelemetryWrite:      {Resource: ResourceDevicesTelemetry, Level: LevelWrite},
	ActionDevicesTelemetryDelete:     {Resource: ResourceDevicesTelemetry, Level: LevelDelete},
	ActionDevicesDiagnosticsRead:     {Resource: ResourceDevicesDiagnostics, Level: LevelRead},
	ActionDevicesDiagnosticsWrite:    {Resource: ResourceDevicesDiagnostics, Level: LevelWrite},
	ActionDevicesDiagnosticsDelete:   {Resource: ResourceDevicesDiagnostics, Level: LevelDelete},
	ActionDevicesLogsRead:            {Resource: ResourceDevicesLogs, Level: LevelRead},
	ActionDevicesLogsWrite:           {Resource: ResourceDevicesLogs, Level: LevelWrite},
	ActionDevicesLogsDelete:          {Resource: ResourceDevicesLogs, Level: LevelDelete},
	ActionDevicesNotificationsRead:   {Resource: ResourceDevicesNotifications, Level: LevelRead},
	ActionDevicesNotificationsWrite:  {Resource: ResourceDevicesNotifications, Level: LevelWrite},
	ActionDevicesNotificationsDelete: {Resource: ResourceDevicesNotifications, Level: LevelDelete},
	ActionHostedAppsRead:             {Resource: ResourceHostedApps, Level: LevelRead},
	ActionAlertsRead:                 {Resource: ResourceAlerts, Level: LevelRead},
	ActionAlertsWrite:                {Resource: ResourceAlerts, Level: LevelWrite},
	ActionAlertsDelete:               {Resource: ResourceAlerts, Level: LevelDelete},
	ActionServiceAccountsRead:        {Resource: ResourceServiceAccounts, Level: LevelRead},
	ActionServiceAccountsWrite:       {Resource: ResourceServiceAccounts, Level: LevelWrite},
	ActionServiceAccountsDelete:      {Resource: ResourceServiceAccounts, Level: LevelDelete},
	ActionAnnotationsRead:            {Resource: ResourceAnnotations, Level: LevelRead},
	ActionAnnotationsWrite:           {Resource: ResourceAnnotations, Level: LevelWrite},
	ActionAnnotationsDelete:          {Resource: ResourceAnnotations, Level: LevelDelete},
	ActionProvisioningRead:           {Resource: ResourceProvisioning, Level: LevelRead},
	ActionProvisioningWrite:          {Resource: ResourceProvisioning, Level: LevelWrite},
	ActionProvisioningDelete:         {Resource: ResourceProvisioning, Level: LevelDelete},
	ActionUpdatesRead:                {Resource: ResourceUpdates, Level: LevelRead},
	ActionUpdatesWrite:               {Resource: ResourceUpdates, Level: LevelWrite},
	ActionUpdatesDelete:              {Resource: ResourceUpdates, Level: LevelDelete},
	ActionMembersRead:                {Resource: ResourceMembers, Level: LevelRead},
	ActionMembersWrite:               {Resource: ResourceMembers, Level: LevelWrite},
	ActionMembersDelete:              {Resource: ResourceMembers, Level: LevelDelete},
	ActionAuditRead:                  {Resource: ResourceAudit, Level: LevelRead},
	ActionSettingsRead:               {Resource: ResourceSettings, Level: LevelRead},
	ActionSettingsWrite:              {Resource: ResourceSettings, Level: LevelWrite},
	ActionSettingsDelete:             {Resource: ResourceSettings, Level: LevelDelete},
	ActionInstanceRead:               {Resource: ResourceInstance, Level: LevelRead},
	ActionInstanceWrite:              {Resource: ResourceInstance, Level: LevelWrite},
	ActionInstanceDelete:             {Resource: ResourceInstance, Level: LevelDelete},
}

// actionAccessOverrides pins the write actions that are more dangerous than a
// normal write. Everything else is read → AccessRead, write → AccessWrite,
// delete → AccessAdmin.
var actionAccessOverrides = map[Action]AccessLevel{
	ActionDevicesShellWrite:      AccessAdmin,
	ActionDevicesUSBWrite:        AccessAdmin,
	ActionDevicesAssignmentWrite: AccessAdmin,
	ActionDevicesDelete:          AccessAdmin,
	ActionServiceAccountsWrite:   AccessAdmin,
	ActionProvisioningWrite:      AccessAdmin,
	ActionSettingsWrite:          AccessAdmin,
	ActionInstanceWrite:          AccessAdmin,
	ActionInstanceDelete:         AccessAdmin,
}

// ResourceForAction returns the resource a canonical action belongs to.
func ResourceForAction(a Action) (Resource, bool) {
	spec, ok := resourceByAction[a]
	return spec.Resource, ok
}

// LevelForAction returns the level a canonical action grants.
func LevelForAction(a Action) (Level, bool) {
	spec, ok := resourceByAction[a]
	return spec.Level, ok
}

// ResourceSpecs returns the catalog rows in declaration order.
func ResourceSpecs() []ResourceSpec {
	out := make([]ResourceSpec, len(resourceSpecs))
	copy(out, resourceSpecs)
	return out
}
