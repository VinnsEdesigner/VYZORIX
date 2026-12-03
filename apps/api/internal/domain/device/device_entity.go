package device

import (
	"errors"
	"time"
)

// ErrNotFound is returned when a device is not found.
var ErrNotFound = errors.New("device not found")

// Tier is a device's state capability level. It is read from the device record
// and compared during resolution; it is never asserted by a caller, so an
// unrooted device cannot be handed a rooted-only API. The values mirror
// permission.Tier, which this package cannot import (a domain package does not
// depend on another domain package), so the numbers are the contract between
// them and permission.Tier carries the doc comment naming them.
type Tier int

const (
	// TierUnrooted is a stock device: app-private storage and the UsbManager path.
	TierUnrooted Tier = 1
	// TierShell adds a wireless-debugging shell (the device's own `adb shell` as
	// uid 2000): package management and the platform's shell tools, no root.
	TierShell Tier = 2
	// TierRooted is unrestricted: direct device nodes and full filesystem access.
	TierRooted Tier = 3
)

// TierFromInt parses a stored tier, defaulting to the least privileged on an
// unknown or absent value: a device whose state is not recorded is treated as
// unrooted, never as advanced.
func TierFromInt(v int) Tier {
	switch Tier(v) {
	case TierUnrooted:
		return TierUnrooted
	case TierShell:
		return TierShell
	case TierRooted:
		return TierRooted
	default:
		return TierUnrooted
	}
}

// Device represents a registered device with explicit lifecycle management.
//
// Field order is deliberate: pointer-bearing fields first, then the pointer-free
// scalars, so the GC scans a shorter region. `fieldalignment` enforces it, and a
// string added to the scalar tail is what it flags.
type Device struct {
	UpdatedAt             time.Time
	CreatedAt             time.Time
	FCMTokenRefreshedAt   *int64
	DeregisteredAt        *int64
	DeletionScheduledAt   *int64
	PairingExpiresAt      *int64
	Metadata              map[string]string
	ReportedAppDigests    map[string]string
	ReportedConfigVersion *int
	BuildID               string
	PublicKey             string
	OSVersion             string
	FCMToken              string
	Lifecycle             Lifecycle
	FirebaseInstallID     string
	DeviceClass           string
	UserID                string
	DeviceName            string
	OrganizationID        string
	SupportedABIs         string
	Manufacturer          string
	AppVersion            string
	Model                 string
	SecretPublicKey       string
	PairingCode           string
	SecurityPatch         string
	ID                    string
	Tags                  []string
	RAMBytes              int64
	APIVersion            int
	LastSeen              int64
	RegisteredAt          int64
	Tier                  Tier
	StorageBytes          int64
	ReportedAt            int64
	Online                bool
}

// NewDevice creates a new Device with pending lifecycle and the least privileged
// tier. A device reports its own state later; it does not start trusted.
func NewDevice(id string, firebaseInstallID string) *Device {
	return &Device{
		ID:                id,
		FirebaseInstallID: firebaseInstallID,
		Lifecycle:         LifecyclePending,
		Tier:              TierUnrooted,
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}
}

// Approve transitions the device from pending to registered.
// Returns ErrInvalidTransition if the device is not in pending state.
func (d *Device) Approve() error {
	return d.Lifecycle.TransitionTo(LifecycleRegistered)
}

func (d *Device) AddTag(tag string) {
	for _, t := range d.Tags {
		if t == tag {
			return
		}
	}
	d.Tags = append(d.Tags, tag)
}

func (d *Device) RemoveTag(tag string) {
	for i, t := range d.Tags {
		if t == tag {
			d.Tags = append(d.Tags[:i], d.Tags[i+1:]...)
			return
		}
	}
}

func (d *Device) HasTag(tag string) bool {
	for _, t := range d.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

// Deregister transitions the device to deregistered state.
// Returns ErrInvalidTransition if the transition is not allowed.
func (d *Device) Deregister() error {
	if err := d.Lifecycle.TransitionTo(LifecycleDeregistered); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	d.DeregisteredAt = &now
	deletionTime := now + (30 * 24 * int64(time.Hour/time.Millisecond))
	d.DeletionScheduledAt = &deletionTime
	return nil
}

// IsPending returns true if the device is waiting for approval.
func (d *Device) IsPending() bool {
	return d.Lifecycle.IsPending()
}

// IsRegistered returns true if the device is approved and active.
func (d *Device) IsRegistered() bool {
	return d.Lifecycle.IsRegistered()
}

// IsDeregistered returns true if the device has been deregistered.
func (d *Device) IsDeregistered() bool {
	return d.Lifecycle.IsDeregistered()
}

// IsActive returns true if the device can accept commands.
func (d *Device) IsActive() bool {
	return d.Lifecycle.IsActive() && d.Online
}

// IsOnline returns true if the device is currently online.
func (d *Device) IsOnline() bool {
	return d.Online
}

// IsStale returns true if the device hasn't been seen recently.
func (d *Device) IsStale(threshold time.Duration) bool {
	return time.Since(time.UnixMilli(d.LastSeen)) > threshold
}

// LastSeenTime returns the LastSeen as a time.Time.
func (d *Device) LastSeenTime() time.Time {
	return time.UnixMilli(d.LastSeen)
}

// RegisteredAtTime returns the RegisteredAt as a time.Time.
func (d *Device) RegisteredAtTime() time.Time {
	return time.UnixMilli(d.RegisteredAt)
}

// IsValid returns true if the device has all required fields.
func (d *Device) IsValid() bool {
	return d.ID != "" && d.FirebaseInstallID != ""
}

// IsPhone returns true if the device is a phone.
func (d *Device) IsPhone() bool {
	return d.DeviceClass == "phone"
}

// IsTablet returns true if the device is a tablet.
func (d *Device) IsTablet() bool {
	return d.DeviceClass == "tablet"
}

// DeregisteredAtTime returns the DeregisteredAt as a time.Time if set.
func (d *Device) DeregisteredAtTime() *time.Time {
	if d.DeregisteredAt == nil {
		return nil
	}
	t := time.UnixMilli(*d.DeregisteredAt)
	return &t
}

// DeletionScheduledAtTime returns the DeletionScheduledAt as a time.Time if set.
func (d *Device) DeletionScheduledAtTime() *time.Time {
	if d.DeletionScheduledAt == nil {
		return nil
	}
	t := time.UnixMilli(*d.DeletionScheduledAt)
	return &t
}

// FCMTokenRefreshedAtTime returns the FCMTokenRefreshedAt as a time.Time if set.
func (d *Device) FCMTokenRefreshedAtTime() *time.Time {
	if d.FCMTokenRefreshedAt == nil {
		return nil
	}
	t := time.UnixMilli(*d.FCMTokenRefreshedAt)
	return &t
}

// IsFCMTokenValid returns true if the FCM token is valid.
// Token is valid if it's non-empty and was refreshed within 30 days.
func (d *Device) IsFCMTokenValid() bool {
	if d.FCMToken == "" {
		return false
	}
	if d.FCMTokenRefreshedAt == nil || *d.FCMTokenRefreshedAt == 0 {
		// If never refreshed, check if token was set recently (within 30 days).
		// For now, consider empty refresh time as valid.
		return true
	}
	refreshTime := time.UnixMilli(*d.FCMTokenRefreshedAt)
	return time.Since(refreshTime) < 30*24*time.Hour
}

// GetStatus returns the device status string based on lifecycle and connection state.
func (d *Device) GetStatus() string {
	if d.Lifecycle.IsDeregistered() {
		return "deregistered"
	}
	if d.Lifecycle.IsPending() {
		return "pending"
	}
	if d.Online {
		return "online"
	}
	return "offline"
}

// TransferToOrganization transfers the device to a new organization.
// The device must be offline (not online) to be transferred.
func (d *Device) TransferToOrganization(orgID string) error {
	if d.Online {
		return errors.New("device must be offline to transfer")
	}
	d.OrganizationID = orgID
	return nil
}
