package permission

import "sort"

// Grant sets are the resource rows of the permission catalog. Each set expands
// to the concrete levels its resource supports: read, write and delete. A
// one-level resource (audit, hosted apps) is still a row; it is not an alias,
// it is simply the only level that resource has.
var actionSets = func() map[Action][]Action {
	out := make(map[Action][]Action, len(resourceSpecs))
	for _, spec := range resourceSpecs {
		members := make([]Action, 0, len(spec.Levels))
		for _, level := range spec.Levels {
			members = append(members, Action(string(spec.Resource)+"."+string(level)))
		}
		out[Action(spec.Resource)] = members
	}
	return out
}()

// IsActionSet reports whether an action is a resource row in the catalog.
func IsActionSet(a Action) bool {
	_, ok := actionSets[a]
	return ok
}

// ExpandAction returns the concrete actions an action expands to. A base action
// expands to itself; a resource row expands to its levels.
func ExpandAction(a Action) []Action {
	if members, ok := actionSets[a]; ok {
		return members
	}
	return []Action{a}
}

// ExpandActionSets expands every resource row into its concrete levels. The
// result contains only base actions, so a row gives the same reach as granting
// its levels separately.
func ExpandActionSets(perms ScopedPermissions) ScopedPermissions {
	if len(perms) == 0 {
		return perms
	}
	seen := make(map[ScopedPermission]struct{}, len(perms))
	out := make(ScopedPermissions, 0, len(perms))
	for _, p := range perms {
		for _, base := range ExpandAction(p.Action) {
			sp := ScopedPermission{Action: base, Scope: p.Scope}
			if _, ok := seen[sp]; !ok {
				seen[sp] = struct{}{}
				out = append(out, sp)
			}
		}
	}
	return out
}

// ActionSets returns the catalog rows and their levels, for introspection.
func ActionSets() map[Action][]Action {
	out := make(map[Action][]Action, len(actionSets))
	for k, v := range actionSets {
		out[k] = append([]Action(nil), v...)
	}
	return out
}

// AllActionSets returns the org-visible catalog rows, sorted by name. Instance
// authority is deployment-wide and is not an organisation grant, so it is not
// listed here.
func AllActionSets() []Action {
	out := make([]Action, 0, len(actionSets))
	for _, spec := range resourceSpecs {
		if spec.Scope == ScopeInstance {
			continue
		}
		out = append(out, Action(spec.Resource))
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Device API catalog — the single source of truth for what each device API
// requires. One entry per API; nothing else in the system repeats it. The
// device's @VyzorixApi annotation, where one exists, is documentation only and is
// never consulted, so it cannot drift into authority.
//
// Each entry carries both axes: the capability Requirement (does the role hold
// the tags?) and the scoped Action+Scope (on which resource may it act?).
// Resolution is ResolveSessionCapability in grants.go.

// ApiRequirement is the requirement for one device API.
type ApiRequirement struct {
	// Action is the resource action evaluated against the scoped engine, e.g.
	// ActionDevicesRead for a read-only device API.
	Action Action
	// Scope is the resource scope prefix, e.g. ScopeDevices. The concrete scope
	// (devices:imei:<id>) is built by the caller from the target device.
	Scope string
	// Tags is the capability requirement.
	Tags Requirement
	// MinTier is the lowest device tier that can serve the API. Resolution
	// intersects on it, so an unrooted device never receives a root-only API.
	MinTier Tier
}

// DeviceAPICatalog maps an API name to its requirement. This is the authority;
// adding an API is one entry here plus its handler.
var DeviceAPICatalog = map[string]ApiRequirement{
	// Battery: no runtime permission, public read.
	"battery": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	// Device identity and platform facts: public read.
	"device_info": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	// Internal storage capacity: app-visible data, read.
	"storage": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	// Connectivity state: public read.
	"network": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	// Recent logcat: private, readable by user and above.
	"logcat": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpRead, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	// Session open/close/resize: a shell is arbitrary code execution, so it is
	// its own capability and never implied by command.execute.
	"session": {
		Action:  ActionDevicesShellWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpWrite, ProtectionDangerous, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	// USB: reachable two ways. Unrooted (tier 1) through UsbManager and a handed
	// fd; rooted (tier 2) through the device nodes directly. Any expresses the
	// alternative a flat conjunction cannot, and MinTier stays 1 because the
	// UsbManager path serves an unrooted device.
	"usb": {
		Action:  ActionDevicesUSBWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{HwUsb, DataHardware, OpWrite, ProtectionSignature, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	// USB device-node access: rooted devices only. This is the tier-2-only entry —
	// an unrooted device can never be handed it, because resolution intersects on
	// MinTier.
	"usb_nodes": {
		Action:  ActionDevicesUSBWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{HwUsb, DataHardware, OpWrite, ProtectionSignature}},
		MinTier: TierRooted,
	},
	// The concrete USB APIs the device serves. Each is read-or-write as the device
	// declares it: usb_state reads the attachment list, usb_attach/usb_detach claim
	// and release a device (the write half). All three carry the hardware tags, so
	// the role that holds usb.manage reaches them and no other role does.
	"usb_state": {
		Action:  ActionDevicesUSBWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{HwUsb, DataHardware, OpRead, ProtectionSignature, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"usb_attach": {
		Action:  ActionDevicesUSBWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{HwUsb, DataHardware, OpWrite, ProtectionSignature, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"usb_detach": {
		Action:  ActionDevicesUSBWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{HwUsb, DataHardware, OpWrite, ProtectionSignature, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	// Full filesystem read: rooted devices only. A shell (tier 2) cannot read the
	// app-private tree or /data, so it is not enough for this API.
	"filesystem": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpRead, VisibilityPrivate}},
		MinTier: TierRooted,
	},
	// --- The device's own API surface, mirroring android-core's ApiCatalogue. ---
	// Each entry's tags are the device handler's declared @VyzorixApi tags, so the
	// server's decision and the device's classification cannot drift. A read is
	// device.read; a write is command.execute (the action the scoped engine gates).
	"accessibility": {
		Action:  ActionDevicesCommandsWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpWrite, ProtectionSignature, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"airplane_mode": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"app_ops": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpRead, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"app_storage": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"audio_state": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"battery_history": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"bluetooth_control": {
		Action:  ActionDevicesCommandsWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataHardware, OpWrite, ProtectionDangerous, VisibilityPrivate, HwBluetooth}},
		MinTier: TierUnrooted,
	},
	"bluetooth_state": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"brightness": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"build_fingerprint": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"call_capability": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"call_control": {
		Action:  ActionDevicesCommandsWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpWrite, ProtectionDangerous, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"camera_list": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"clipboard_state": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"container_status": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpRead, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"cpu_info": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"default_apps": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"developer_options": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"device_admin_action": {
		Action:  ActionDevicesCommandsWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpWrite, ProtectionSignature, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"device_admin_request": {
		Action:  ActionDevicesCommandsWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpWrite, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"device_credentials": {
		Action:  ActionDevicesCommandsWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpWrite, ProtectionSignature, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"device_owner": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"device_owner_capabilities": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"display_info": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"dns_servers": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"do_not_disturb": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"escalation_recon": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpRead, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"external_storage": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"file_descriptors": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"font_scale": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"haptic_settings": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"input_devices": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"input_method": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"installed_apps": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"kernel_info": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"load_average": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"locale_info": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"location": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpRead, ProtectionDangerous, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"memory_info": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"mount_points": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"network_interfaces": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"nfc_state": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"notification_policy": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"package_info": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"packages_dump": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"phone_state": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionDangerous, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"phone_state_detailed": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpRead, ProtectionDangerous, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"power_save": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"process_list": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"proxy_state": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"rotation_state": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"screen_state": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"screen_timeout": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"security_patch": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"sensor_list": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"sms_capability": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionDangerous, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"sms_read": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpRead, ProtectionDangerous, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"sms_received": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpRead, ProtectionDangerous, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"storage_all_files": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionDangerous, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"storage_volumes": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"system_properties": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"systemui_state": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"thermal": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"time_info": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"usb_control": {
		Action:  ActionDevicesCommandsWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataHardware, OpWrite, ProtectionSignature, VisibilityPrivate, HwUsb}},
		MinTier: TierUnrooted,
	},
	"user_restrictions": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPublic, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"vpn_state": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"wallpaper": {
		Action:  ActionDevicesCommandsWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpWrite, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"wifi_control": {
		Action:  ActionDevicesCommandsWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataHardware, OpWrite, ProtectionDangerous, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	"wifi_state": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataApp, OpRead, ProtectionNormal, VisibilityPublic}},
		MinTier: TierUnrooted,
	},
	"wireless_debug": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpRead, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierUnrooted,
	},
	// The wireless-debugging shell. It needs the shell tier: the API is only useful
	// when a verified `adb shell` exists, and the tier is what says so.
	"adb_shell": {
		Action:  ActionDevicesRead,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpRead, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierShell,
	},
	"adb_shell_set": {
		Action:  ActionDevicesCommandsWrite,
		Scope:   ScopeDevices,
		Tags:    Requirement{All: []Tag{DataPrivate, OpWrite, ProtectionNormal, VisibilityPrivate}},
		MinTier: TierShell,
	},
}

// ApiRequirementFor returns the requirement for an API and whether it is known.
// An unknown API is not in the catalog and therefore never resolvable — the
// fail-closed default.
func ApiRequirementFor(api string) (ApiRequirement, bool) {
	req, ok := DeviceAPICatalog[api]
	return req, ok
}

// Resolution lives in ResolveSessionCapability (grants.go). There is deliberately
// no second resolver here: an earlier revision had one that applied tags and tier
// but not the resource axis, which meant two functions could disagree about the
// same session. One resolver, one answer.
