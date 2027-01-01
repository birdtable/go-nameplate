package notify

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/godbus/dbus/v5"
)

// The desktop's notification service, as the Desktop Notifications Specification names it.
const (
	serviceName = "org.freedesktop.Notifications"
	servicePath = "/org/freedesktop/Notifications"
)

// send hands m to the desktop's service, over a connection of its own that it closes again.
func send(ctx context.Context, m message) (err error) {
	// This looks for a running bus and never starts one.
	conn, err := dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	if err != nil {
		return noBus(ctx, err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := conn.Auth(nil); err != nil {
		return noBus(ctx, err)
	}
	if err := conn.Hello(); err != nil {
		return noBus(ctx, err)
	}
	service := conn.Object(serviceName, servicePath)

	// Asked for each notification: another service may have taken the name since the last one. Without an
	// answer it is not known whether the text is read as markup, so nothing is sent.
	var can []string
	if err := service.CallWithContext(ctx, serviceName+".GetCapabilities", 0).Store(&can); err != nil {
		return refused(ctx, err)
	}
	text := m.text
	if slices.Contains(can, "body-markup") {
		text = escape(text)
	}

	// No hints. With the hint desktop-entry GNOME takes a notification away as soon as its sender leaves the
	// bus, which is at the end of this function. The icon is found by the identifier, the name under which
	// `nameplate linux` writes it. The title goes as it is: the specification has markup in the text alone.
	sent := service.CallWithContext(ctx, serviceName+".Notify", 0,
		m.name, uint32(0), m.identifier, m.title, text, []string{}, map[string]dbus.Variant{}, int32(-1))
	if sent.Err != nil {
		return refused(ctx, sent.Err)
	}
	return nil
}

// escape writes the characters that mean something in markup so that they are shown.
func escape(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text)
}

// noBus is the error for a session bus that is not there or takes no connection. A context that ended closes
// the connection, and is then the reason.
func noBus(ctx context.Context, err error) error {
	if err := ended(ctx); err != nil {
		return err
	}
	return fmt.Errorf("%w: the session bus: %w", ErrNoService, err)
}

// refused is the error for a call that the service did not take, or that found no service.
func refused(ctx context.Context, err error) error {
	if err := ended(ctx); err != nil {
		return err
	}
	if answer, ok := errors.AsType[dbus.Error](err); ok &&
		(answer.Name == "org.freedesktop.DBus.Error.ServiceUnknown" ||
			strings.HasPrefix(answer.Name, "org.freedesktop.DBus.Error.Spawn.")) {
		return fmt.Errorf("%w: %w", ErrNoService, err)
	}
	return fmt.Errorf("notify: the desktop's notification service: %w", err)
}
