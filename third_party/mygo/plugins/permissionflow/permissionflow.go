// Package permissionflow checks and asks for the permissions the system
// keeps for the user to give, such as Accessibility, Screen Recording and
// the microphone, and guides the user to where they give them:
//
//	st, err := permissionflow.Check(permissionflow.Accessibility)
//	if st != permissionflow.Granted {
//		st, err = permissionflow.Guide(ctx, permissionflow.Accessibility, permissionflow.GuideOptions{})
//	}
//
// On macOS, Guide opens the page of System Settings (Privacy & Security)
// and, on pages where the user can add apps, shows a panel that follows
// the window. On macOS 27.3 and later it shows the steps beside the window.
// On earlier versions it holds the app to drag into the list. On Windows,
// it opens the page of Settings (Privacy & security). On phones, Request is the
// system's prompt and Guide opens the app's page of the system's settings, for
// what the user turned down: the camera, the microphone, photos, contacts,
// notifications and on Android location and Bluetooth. Linux and browsers
// keep no such permissions for apps, and return errors.ErrUnsupported.
//
// Every function is safe to call from any goroutine. OpenSettings and
// Guide need App.Run started, and those that wait (Request, Wait and
// Guide) must not be called from the main thread, which they would block.
package permissionflow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/l10n"
)

// A Permission is something the system lets the user give apps.
type Permission string

// Permissions. Which of them a system has, and which of those it can tell
// about without asking, is in the documentation of each.
const (
	// Accessibility lets the app control the computer through the
	// accessibility API: read other apps' windows, move them, and send
	// them input. On macOS 27.3 and later this is System & App Protection
	// Override. Access to selected apps alone does not count as Granted.
	// macOS only.
	Accessibility Permission = "accessibility"
	// ScreenRecording lets the app capture the screen and its audio.
	// macOS only: Windows lets desktop apps capture it. macOS reports
	// a change only after the app starts again.
	ScreenRecording Permission = "screen-recording"
	// InputMonitoring lets the app read the keyboard and the mouse while
	// other apps are in front. macOS only.
	InputMonitoring Permission = "input-monitoring"
	// FullDiskAccess lets the app read the files that macOS protects, such
	// as Mail's and Safari's: macOS and Android. macOS has no API for it:
	// Check tries to read a protected file. On Android it is All files
	// access, to read and write any file of the shared storage
	// (/sdcard) by its path: from Android 11 a switch in Settings, with no
	// prompt (Guide opens it), which needs MANAGE_EXTERNAL_STORAGE among
	// android.permissions; before, the prompt of READ_EXTERNAL_STORAGE and
	// WRITE_EXTERNAL_STORAGE, which it needs too.
	FullDiskAccess Permission = "full-disk-access"
	// AppManagement lets the app update and delete other apps. macOS only,
	// and Check can't tell.
	AppManagement Permission = "app-management"
	// DeveloperTools lets the app run software that doesn't meet the
	// system's security policy, as debuggers do. macOS only, and Check
	// can't tell.
	DeveloperTools Permission = "developer-tools"
	// Microphone lets the app record audio: macOS and Windows. Requesting
	// it on macOS needs NSMicrophoneUsageDescription in the Info.plist
	// (macos.infoPlist in mygo.config.ts).
	Microphone Permission = "microphone"
	// Camera lets the app record video: macOS and Windows. Requesting it
	// on macOS needs NSCameraUsageDescription in the Info.plist.
	Camera Permission = "camera"
	// Calendars lets the app read and change the user's calendars. macOS
	// only. Requesting it needs NSCalendarsUsageDescription in the
	// Info.plist, and NSCalendarsFullAccessUsageDescription on macOS 14
	// and later.
	Calendars Permission = "calendars"
	// Reminders lets the app read and change the user's reminders. macOS
	// only. Requesting it needs NSRemindersUsageDescription in the
	// Info.plist, and NSRemindersFullAccessUsageDescription on macOS 14
	// and later.
	Reminders Permission = "reminders"
	// Bluetooth lets the app use Bluetooth devices. macOS only. Requesting
	// it needs NSBluetoothAlwaysUsageDescription in the Info.plist.
	Bluetooth Permission = "bluetooth"
	// MediaAppleMusic lets the app use the user's Apple Music library.
	// macOS only, and Check can't tell.
	MediaAppleMusic Permission = "media-apple-music"
	// Photos lets the app read the user's library of photos: iOS and Android.
	// The system's picker needs it not (plugins/imagepicker). iOS needs
	// NSPhotoLibraryUsageDescription in the Info.plist, and Android
	// READ_MEDIA_IMAGES among android.permissions.
	Photos Permission = "photos"
	// Contacts lets the app read the user's contacts: iOS and Android. iOS
	// needs NSContactsUsageDescription, Android READ_CONTACTS.
	Contacts Permission = "contacts"
	// Notifications lets the app show notifications: iOS and Android.
	Notifications Permission = "notifications"
	// Location lets the app know where the device is while it is in use:
	// Android (plugins/location asks on both).
	Location Permission = "location"
)

// All returns every permission, in the order of System Settings.
func All() []Permission {
	return []Permission{
		Accessibility, ScreenRecording, InputMonitoring, FullDiskAccess,
		AppManagement, DeveloperTools, Microphone, Camera, Calendars,
		Reminders, Bluetooth, MediaAppleMusic,
	}
}

// OnPhones returns the permissions phones keep.
func OnPhones() []Permission {
	return []Permission{Camera, Microphone, Photos, Contacts, Notifications, Location, Bluetooth, Calendars}
}

var titles = map[Permission]string{
	Accessibility:   "Accessibility",
	ScreenRecording: "Screen Recording",
	InputMonitoring: "Input Monitoring",
	FullDiskAccess:  "Full Disk Access",
	AppManagement:   "App Management",
	DeveloperTools:  "Developer Tools",
	Microphone:      "Microphone",
	Camera:          "Camera",
	Calendars:       "Calendars",
	Reminders:       "Reminders",
	Bluetooth:       "Bluetooth",
	MediaAppleMusic: "Media & Apple Music",
}

// phoneTitles names the permissions only phones keep.
var phoneTitles = map[Permission]string{
	Photos:        "Photos",
	Contacts:      "Contacts",
	Notifications: "Notifications",
	Location:      "Location",
}

// Title returns the name of the permission as the system's settings show
// it, in the language the app shows: "Screen Recording" in English.
func (p Permission) Title() string {
	if _, ok := titles[p]; ok {
		return title(p, localizedTitle(p, i18n.Locale()))
	}
	if t, ok := phoneTitles[p]; ok {
		return t
	}
	return string(p)
}

func localizedTitle(p Permission, locale string) string {
	msgs := l10n.In(locale)
	switch p {
	case Accessibility:
		return msgs.PermissionAccessibility()
	case ScreenRecording:
		return msgs.PermissionScreenRecording()
	case InputMonitoring:
		return msgs.PermissionInputMonitoring()
	case FullDiskAccess:
		return msgs.PermissionFullDiskAccess()
	case AppManagement:
		return msgs.PermissionAppManagement()
	case DeveloperTools:
		return msgs.PermissionDeveloperTools()
	case Microphone:
		return msgs.PermissionMicrophone()
	case Camera:
		return msgs.PermissionCamera()
	case Calendars:
		return msgs.PermissionCalendars()
	case Reminders:
		return msgs.PermissionReminders()
	case Bluetooth:
		return msgs.PermissionBluetooth()
	case MediaAppleMusic:
		return msgs.PermissionMediaAppleMusic()
	default:
		return string(p)
	}
}

func (p Permission) String() string { return string(p) }

func (p Permission) valid() bool {
	if _, ok := titles[p]; ok {
		return true
	}
	_, ok := phoneTitles[p]
	return ok
}

// Status is whether the app has a permission.
type Status int

// Statuses.
const (
	// Unknown is when the system can't tell without asking, or has no API
	// to tell.
	Unknown Status = iota
	// NotDetermined is when the user hasn't been asked yet: Request asks.
	// macOS doesn't tell for Accessibility, Screen Recording and Input
	// Monitoring, which are Denied until granted.
	NotDetermined
	// Denied is when the user said no: only the system's settings change
	// it (see OpenSettings and Guide).
	Denied
	// Granted is when the app has the permission.
	Granted
	// Restricted is when system policy or parental controls deny the
	// permission and the user cannot change it in system settings.
	Restricted
)

func (s Status) String() string {
	switch s {
	case NotDetermined:
		return "not determined"
	case Denied:
		return "denied"
	case Granted:
		return "granted"
	case Restricted:
		return "restricted"
	}
	return "unknown"
}

// ErrUsageDescription is returned by Request on macOS when the app's
// Info.plist lacks the description of why it asks, without which macOS
// would end the app. On phones Request returns it when the app doesn't
// declare the permission (its Info.plist on iOS, android.permissions on
// Android), and OpenSettings for All files access on Android.
var ErrUsageDescription = errors.New("permissionflow: the Info.plist lacks the usage description")

// Check reports whether the app has p, without asking the user. It
// returns errors.ErrUnsupported when the system keeps no such permission
// for apps, and Unknown when it does but can't tell.
func Check(p Permission) (Status, error) {
	if !p.valid() {
		return Unknown, fmt.Errorf("permissionflow: unknown permission %q", p)
	}
	return check(p)
}

// Allowed reports whether the app may use what p guards: when it has p,
// or when the system doesn't ask for it, as Linux doesn't for the
// microphone. It is false in browsers.
func Allowed(p Permission) bool {
	st, err := Check(p)
	if errors.Is(err, errors.ErrUnsupported) {
		return ungated
	}
	return st == Granted
}

// Request asks the user for p with the system's own prompt, when it has
// one and hasn't asked yet, and returns the status it then has. macOS asks
// once for each app: after that Request only reports, and the user
// changes their mind in System Settings (see OpenSettings and Guide). For
// the permissions without a prompt (Full Disk Access, App Management,
// Developer Tools, Media & Apple Music, and all of them on Windows), it
// reports what Check does.
//
// For Accessibility, Screen Recording and Input Monitoring on macOS,
// Request can return before the user grants access in System Settings
// (see Wait). Since macOS 27.3 an Accessibility request can put the app
// in the Recently Requested menu without showing a prompt (see Guide).
func Request(ctx context.Context, p Permission) (Status, error) {
	if !p.valid() {
		return Unknown, fmt.Errorf("permissionflow: unknown permission %q", p)
	}
	return request(ctx, p)
}

// OpenSettings opens the page for p in Privacy & Security on macOS or
// Privacy & security on Windows. On macOS 27.3 and later, a call for
// FullDiskAccess opens Privacy & Security, where the user selects Full
// Disk Access. It returns errors.ErrUnsupported when the system has no
// such page.
func OpenSettings(p Permission) error {
	if !p.valid() {
		return fmt.Errorf("permissionflow: unknown permission %q", p)
	}
	return openSettings(p)
}

// pollInterval is how often Wait and Guide check the permission.
const pollInterval = 250 * time.Millisecond

// Wait waits until the app has p, and returns Granted, or until ctx is
// done. It returns at once, with the status, when Check can't tell
// (Unknown), when system policy restricts p (Restricted), or when Check
// returns an error.
func Wait(ctx context.Context, p Permission) (Status, error) {
	return wait(ctx, func() (Status, error) { return Check(p) }, pollInterval)
}

func wait(ctx context.Context, check func() (Status, error), every time.Duration) (Status, error) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		st, err := check()
		if err != nil || st == Granted || st == Unknown || st == Restricted {
			return st, err
		}
		select {
		case <-ctx.Done():
			return st, ctx.Err()
		case <-t.C:
		}
	}
}

// GuideOptions configures Guide.
type GuideOptions struct {
	// App is the path of the app the user adds in System Settings on
	// macOS: the .app bundle the program runs from when it is
	// empty, or the program itself when it isn't in one, as with go run
	// (macOS gives the permission to the app that started it, such as
	// the terminal, which is the one to drag then).
	App string
	// Name is the name the panel gives the app: App's without its
	// extension when it is empty.
	Name string
}

// Guide opens the page of the system's settings where the user gives p,
// as OpenSettings does, and waits for the user to give it.
//
// On macOS, for Accessibility, Screen Recording, Input Monitoring, Full
// Disk Access, App Management, Developer Tools, Bluetooth and Media &
// Apple Music, a panel follows System Settings without taking focus.
// On macOS 27.3 and later it shows how to add the app with +. For
// Accessibility, Guide first requests access for the running app so it
// can appear under Recently Requested, unless App names another app.
// The user can drag the app into the file picker. On earlier versions
// the user drags it directly into the list. Starting another Guide closes
// the previous panel and returns from its Guide.
//
// Guide returns when the app has p (when Check can tell), when p is
// Restricted, when the user closes the panel or System Settings, or when
// ctx is done, with ctx's error. It returns the status of p then, which
// is Unknown when Check can't tell. On Windows it returns when the app
// has p or when ctx is done.
func Guide(ctx context.Context, p Permission, opts GuideOptions) (Status, error) {
	if !p.valid() {
		return Unknown, fmt.Errorf("permissionflow: unknown permission %q", p)
	}
	return guide(ctx, p, opts)
}
