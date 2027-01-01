package notify

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
)

// The classes of Windows that show a notification, and the interfaces of theirs that are called here.
const (
	managerClass  = "Windows.UI.Notifications.ToastNotificationManager"
	managerID     = "{50ac103f-d235-4598-bbef-98fe4d1a3ad4}" // IToastNotificationManagerStatics
	toastClass    = "Windows.UI.Notifications.ToastNotification"
	toastID       = "{04124b20-82c6-4229-b109-fd9ed4662b53}" // IToastNotificationFactory
	documentClass = "Windows.Data.Xml.Dom.XmlDocument"
	documentID    = "{f7f3a506-1e87-42d6-bcfb-b8c809fa5494}" // IXmlDocument
	loaderID      = "{6cd0e74e-ee65-4489-9ebf-ca43e87ba637}" // IXmlDocumentIO
)

// The methods that are called here, by their place in their interface. Six that every interface has come first.
const (
	createToastNotifierWithID = 7 // IToastNotificationManagerStatics
	createToastNotification   = 6 // IToastNotificationFactory
	loadXML                   = 6 // IXmlDocumentIO
	showToast                 = 6 // IToastNotifier
	getSetting                = 8 // IToastNotifier
)

// What Windows answers, where it means something to a caller.
const (
	alreadyStarted     = 0x00000001 // S_FALSE
	startedOtherwise   = 0x80010106 // RPC_E_CHANGED_MODE
	classNotRegistered = 0x80040154 // REGDB_E_CLASSNOTREG
	elementNotFound    = 0x80070490 // ERROR_NOT_FOUND
)

// answerBits are those of an answer: Windows leaves the upper half of a 64-bit register as it was.
const answerBits = 0xFFFFFFFF

// reference is how a text starts that Windows takes for the name of a text in the program's resources. It
// then shows that one, or nothing.
var reference = regexp.MustCompile(`(?i)ms-resource:`)

// send hands m to Windows. The calls take no context, so they run beside it: when ctx ends first, Windows may
// still show the notification.
func send(ctx context.Context, m message) error {
	if _, err := registered(m.identifier, shownName); err != nil {
		return err
	}
	answer := make(chan error, 1)
	go func() { answer <- toast(m) }()
	select {
	case err := <-answer:
		return err
	case <-ctx.Done():
		return ended(ctx)
	}
}

// toast shows m. All its calls come from one thread, as Windows wants it.
func toast(m message) (err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const manyThreads = 1
	switch err := ole.RoInitialize(manyThreads); code(err) {
	case 0, alreadyStarted:
		defer ole.CoUninitialize()
	case startedOtherwise: // by the program itself, which also ends it; the calls work there too
	default:
		return failed("start the Windows Runtime", err)
	}

	notifier, err := newNotifier(m.identifier)
	if err != nil {
		return err
	}
	defer notifier.Release()
	var setting int32
	hr, _, last := syscall.SyscallN(method(notifier, getSetting),
		uintptr(unsafe.Pointer(notifier)), uintptr(unsafe.Pointer(&setting)))
	if err := allowed(hr, uintptr(last), setting); err != nil {
		return err
	}

	notification, err := newNotification(content(m.title, m.text))
	if err != nil {
		return err
	}
	defer notification.Release()
	hr, _, last = syscall.SyscallN(method(notifier, showToast),
		uintptr(unsafe.Pointer(notifier)), uintptr(unsafe.Pointer(notification)))
	return refused("show the notification", hr, uintptr(last))
}

// newNotifier returns what shows the notifications of identifier. The caller releases it.
func newNotifier(identifier string) (notifier *ole.IUnknown, err error) {
	manager, err := ole.RoGetActivationFactory(managerClass, ole.NewGUID(managerID))
	if err != nil {
		return nil, failed("find "+managerClass, err)
	}
	defer manager.Release()
	id, err := ole.NewHString(identifier)
	if err != nil {
		return nil, failed("hand over the identifier", err)
	}
	defer func() { err = errors.Join(err, ole.DeleteHString(id)) }()
	hr, _, last := syscall.SyscallN(method(&manager.IUnknown, createToastNotifierWithID),
		uintptr(unsafe.Pointer(manager)), uintptr(id), uintptr(unsafe.Pointer(&notifier)))
	return notifier, refused("make the sender", hr, uintptr(last))
}

// newNotification returns the notification that source describes. The caller releases it.
func newNotification(source string) (notification *ole.IUnknown, err error) {
	object, err := ole.RoActivateInstance(documentClass)
	if err != nil {
		return nil, failed("make a "+documentClass, err)
	}
	defer object.Release()
	var loader, document *ole.IUnknown
	if err := object.PutQueryInterface(ole.NewGUID(loaderID), &loader); err != nil {
		return nil, failed("use the "+documentClass, err)
	}
	defer loader.Release()
	if err := object.PutQueryInterface(ole.NewGUID(documentID), &document); err != nil {
		return nil, failed("use the "+documentClass, err)
	}
	defer document.Release()
	text, err := ole.NewHString(source)
	if err != nil {
		return nil, failed("hand over the message", err)
	}
	defer func() { err = errors.Join(err, ole.DeleteHString(text)) }()
	hr, _, last := syscall.SyscallN(method(loader, loadXML), uintptr(unsafe.Pointer(loader)), uintptr(text))
	if err := refused("read the message", hr, uintptr(last)); err != nil {
		return nil, err
	}

	factory, err := ole.RoGetActivationFactory(toastClass, ole.NewGUID(toastID))
	if err != nil {
		return nil, failed("find "+toastClass, err)
	}
	defer factory.Release()
	hr, _, last = syscall.SyscallN(method(&factory.IUnknown, createToastNotification),
		uintptr(unsafe.Pointer(factory)), uintptr(unsafe.Pointer(document)), uintptr(unsafe.Pointer(&notification)))
	return notification, refused("make the notification", hr, uintptr(last))
}

// method returns the address of the method at this place of an object's interface.
func method(object *ole.IUnknown, place uintptr) uintptr {
	return *(*uintptr)(unsafe.Add(unsafe.Pointer(object.RawVTable), place*unsafe.Sizeof(place)))
}

// content writes the message that Windows reads. Title and text are text in it and nothing else: no element,
// link, picture or action comes from them. It is ASCII alone, because go-ole hands Windows the number of
// characters where Windows wants that of UTF-16 units: an emoji counts twice there, and would cut off the end.
func content(title, text string) string {
	return `<toast><visual><binding template="ToastGeneric">` +
		`<text>` + escape(title) + `</text><text>` + escape(text) + `</text></binding></visual></toast>`
}

// escape writes s as text in XML, in ASCII. An invisible character before each "ms-resource:" keeps Windows
// from taking s for a reference, whatever stands before it.
func escape(s string) string {
	s = reference.ReplaceAllString(s, "\u200b$0")
	var escaped, ascii strings.Builder
	if err := xml.EscapeText(&escaped, []byte(s)); err != nil {
		return "" // a strings.Builder takes everything
	}
	for _, r := range escaped.String() {
		if r < 0x80 {
			ascii.WriteRune(r)
		} else {
			fmt.Fprintf(&ascii, "&#x%X;", r)
		}
	}
	return ascii.String()
}

// allowed gives the error for Windows' answer to whether this sender may notify. Windows does not know a
// sender before its first message: that is no refusal.
func allowed(hr, last uintptr, setting int32) error {
	if hr&answerBits == elementNotFound {
		return nil
	}
	if err := refused("ask whether the program may notify", hr, last); err != nil {
		return err
	}
	switch setting {
	case 0:
		return nil
	case 1, 2, 3: // for this program, for this user, by an administrator
		return fmt.Errorf("%w: Windows' setting is %d", ErrOff, setting)
	}
	return fmt.Errorf("notify: Windows lets this program send nothing: its setting is %d", setting)
}

// refused is the error for what a method of Windows answered, and nil for 0. The last error of its thread is
// no answer: it only says more about one.
func refused(doing string, hr, last uintptr) error {
	if hr&answerBits == 0 {
		return nil
	}
	return failed(doing, fmt.Errorf("%w, last error %d", ole.NewError(hr&answerBits), last))
}

// failed is the error for a call of Windows that gave one.
func failed(doing string, err error) error {
	if code(err) == classNotRegistered {
		return fmt.Errorf("%w: %s: %w", ErrNoService, doing, err)
	}
	return fmt.Errorf("notify: %s: %w (0x%08X)", doing, err, code(err))
}

// code is the number Windows gave with err, and 0 without an error.
func code(err error) uintptr {
	if answer, ok := errors.AsType[*ole.OleError](err); ok {
		return answer.Code() & answerBits
	}
	return 0
}
