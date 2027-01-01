package notify

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	nameplate "github.com/birdtable/go-nameplate"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// The system's own libraries: for notifications, and for the list of apps that macOS knows.
const (
	framework    = "/System/Library/Frameworks/UserNotifications.framework/UserNotifications"
	coreServices = "/System/Library/Frameworks/CoreServices.framework/CoreServices"
)

// What macOS calls its answers: UNAuthorizationStatus, UNAuthorizationOptions and UNErrorCode.
const (
	statusNotAsked = 0
	statusDenied   = 1

	optionAlert = uint(1 << 2)

	errorDomain     = "UNErrorDomain"
	errorNotAllowed = 1
)

// answer is what macOS says to a question or a notification. Without an error its domain is empty.
type answer struct {
	granted bool
	domain  string
	code    int
}

// register asks the person whether the running program may notify. macOS shows the question once, and gives
// the old answer after that.
func register(ctx context.Context, p nameplate.Part, _ string) error {
	return inApp(p.Identifier, func(center objc.ID) error {
		answered := make(chan answer, 1)
		block := objc.NewBlock(func(_ objc.Block, granted bool, err objc.ID) { answered <- read(granted, err) })
		defer block.Release()
		center.Send(objc.RegisterName("requestAuthorizationWithOptions:completionHandler:"), optionAlert, block)
		a, err := wait(ctx, answered)
		if err != nil || a.granted {
			return err
		}
		status, err := ask(ctx, center)
		if err != nil {
			return err
		}
		return refusal(a, status)
	})
}

// forget does nothing: the answer is the person's, and macOS keeps it.
func forget(string) error { return nil }

// send hands m to macOS, when the person has said yes.
func send(ctx context.Context, m message) error {
	return inApp(m.identifier, func(center objc.ID) error {
		status, err := ask(ctx, center)
		if err != nil {
			return err
		}
		if status == statusNotAsked || status == statusDenied {
			return refusal(answer{}, status)
		}
		// An identifier of its own, because a notification takes the place of an older one with the same.
		request := objc.ID(objc.GetClass("UNNotificationRequest")).Send(
			objc.RegisterName("requestWithIdentifier:content:trigger:"), str(rand.Text()), content(m), objc.ID(0))
		taken := make(chan answer, 1)
		block := objc.NewBlock(func(_ objc.Block, err objc.ID) { taken <- read(err == 0, err) })
		defer block.Release()
		center.Send(objc.RegisterName("addNotificationRequest:withCompletionHandler:"), request, block)
		a, err := wait(ctx, taken)
		if err != nil || a.granted {
			return err
		}
		if status, err = ask(ctx, center); err != nil {
			return err
		}
		return refusal(a, status)
	})
}

// content is m as macOS gets it. Title and text go in as values, never as a format. macOS still takes out
// printf's escapes from a text, and shows "%%" as "%"; of the title Apple's page says nothing of the kind.
func content(m message) objc.ID {
	c := objc.ID(objc.GetClass("UNMutableNotificationContent")).Send(objc.RegisterName("new"))
	c.Send(objc.RegisterName("autorelease"))
	c.Send(objc.RegisterName("setTitle:"), str(m.title))
	c.Send(objc.RegisterName("setBody:"), str(strings.ReplaceAll(m.text, "%", "%%")))
	return c
}

// refusal is the error for an answer that was no yes. Right after a program was installed macOS can refuse
// without asking anybody: the status then still says that nobody was asked, so that is no person's answer.
func refusal(a answer, status int) error {
	notAllowed := a.domain == "" || a.domain == errorDomain && a.code == errorNotAllowed
	switch {
	case notAllowed && status == statusNotAsked:
		return ErrNotAsked
	case notAllowed && status == statusDenied:
		return ErrOff
	}
	return fmt.Errorf("notify: macOS refused, with the error %q %d and the status %d", a.domain, a.code, status)
}

// inApp runs do with the notification center of the running program, when that is the part with this
// identifier and lies in its app. Everywhere else macOS ends a process that asks for the center. It is the
// one way to the center, so that none goes past these checks.
func inApp(identifier string, do func(center objc.ID) error) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("notify: %w", err)
	}
	return inPool(func() error {
		bundle := objc.ID(objc.GetClass("NSBundle")).Send(objc.RegisterName("mainBundle"))
		path := goString(bundle.Send(objc.RegisterName("bundlePath")))
		own := goString(bundle.Send(objc.RegisterName("bundleIdentifier")))
		if !holds(path, executable) {
			return fmt.Errorf("%w: it runs outside its app", ErrNoApp)
		}
		if err := runs(own, identifier); err != nil {
			return err
		}
		if err := list(bundle.Send(objc.RegisterName("bundleURL"))); err != nil {
			return err
		}
		center := objc.ID(objc.GetClass("UNUserNotificationCenter"))
		return do(center.Send(objc.RegisterName("currentNotificationCenter")))
	})
}

// list puts the app at url on the list of apps that macOS knows, and leaves one that is there as it is. A
// process that reaches the notification center before its app is on that list is refused until it ends.
func list(url objc.ID) error {
	library, err := purego.Dlopen(coreServices, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoService, err)
	}
	symbol, err := purego.Dlsym(library, "LSRegisterURL")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoService, err)
	}
	var register func(url objc.ID, update bool) int32
	purego.RegisterFunc(&register, symbol)
	if status := register(url, false); status != 0 {
		return fmt.Errorf("notify: macOS does not take the app on its list: LSRegisterURL gives %d", status)
	}
	return nil
}

// inPool loads the framework and runs do with a pool, which takes back what Objective-C hands out. A pool
// belongs to one thread.
func inPool(do func() error) error {
	if _, err := purego.Dlopen(framework, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return fmt.Errorf("%w: %w", ErrNoService, err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	return do()
}

// holds says whether app is an app and the program executable lies in it. macOS alone does not say so: a
// variable of the environment, CFProcessPath, makes it name any other app as the running one.
func holds(app, executable string) bool {
	if !strings.HasSuffix(app, ".app") {
		return false
	}
	programs := filepath.Join(app, "Contents", "MacOS")
	if _, err := os.Lstat(app); errors.Is(err, fs.ErrNotExist) {
		// It was moved away while the program ran.
		return programs == filepath.Dir(executable)
	}
	// A link may lead to the app. None may lie below it.
	place, err := filepath.EvalSymlinks(app)
	if err != nil {
		return false
	}
	inside, err := filepath.EvalSymlinks(programs)
	if err != nil || inside != filepath.Join(place, "Contents", "MacOS") {
		return false
	}
	program, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return false
	}
	return sameFolder(inside, filepath.Dir(program))
}

// sameFolder says whether a and b are one folder, also when their names differ in case alone.
func sameFolder(a, b string) bool {
	one, err := os.Stat(a)
	if err != nil {
		return false
	}
	other, err := os.Stat(b)
	return err == nil && os.SameFile(one, other)
}

// runs says whether a program in an app with the identifier own is the part with the identifier want.
func runs(own, want string) error {
	if own != want {
		return fmt.Errorf("%w: the running part is %q, not %q", ErrNoApp, own, want)
	}
	return nil
}

// ask returns what macOS says now about the program's notifications.
func ask(ctx context.Context, center objc.ID) (int, error) {
	status := make(chan int, 1)
	block := objc.NewBlock(func(_ objc.Block, settings objc.ID) {
		status <- objc.Send[int](settings, objc.RegisterName("authorizationStatus"))
	})
	defer block.Release()
	center.Send(objc.RegisterName("getNotificationSettingsWithCompletionHandler:"), block)
	return wait(ctx, status)
}

// wait returns what macOS sends, which it does from a thread of its own, or the error of a ctx that ended.
func wait[T any](ctx context.Context, from <-chan T) (T, error) {
	select {
	case got := <-from:
		return got, nil
	case <-ctx.Done():
		var none T
		return none, ended(ctx)
	}
}

// read copies what an answer says, as its error lives no longer than the call that brings it.
func read(granted bool, err objc.ID) answer {
	if err == 0 {
		return answer{granted: granted}
	}
	return answer{
		domain: goString(err.Send(objc.RegisterName("domain"))),
		code:   objc.Send[int](err, objc.RegisterName("code")),
	}
}

// str is s as an NSString, which the pool takes back.
func str(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
}

// goString is an NSString as a string, and "" for none.
func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	return objc.Send[string](s, objc.RegisterName("UTF8String"))
}
