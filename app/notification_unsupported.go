//go:build !viva_host && ((!darwin && !windows) || ios)

package app

func defaultNativeShowNotification(Notification, NotificationEvents) (func(), error) {
	return nil, ErrUnsupported
}
