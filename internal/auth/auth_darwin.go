// Package auth asks the person at the computer to confirm a change, so Claude
// cannot change connections on its own.
package auth

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework LocalAuthentication
#import <Foundation/Foundation.h>
#import <LocalAuthentication/LocalAuthentication.h>

static int authenticate(const char *reason, char **errOut) {
	__block int ok = 0;
	__block NSString *msg = nil;
	LAContext *ctx = [[LAContext alloc] init];
	NSError *canErr = nil;
	if (![ctx canEvaluatePolicy:LAPolicyDeviceOwnerAuthentication error:&canErr]) {
		*errOut = strdup([[canErr localizedDescription] UTF8String]);
		return 0;
	}
	dispatch_semaphore_t sem = dispatch_semaphore_create(0);
	[ctx evaluatePolicy:LAPolicyDeviceOwnerAuthentication
	    localizedReason:[NSString stringWithUTF8String:reason]
	              reply:^(BOOL success, NSError *error) {
		ok = success ? 1 : 0;
		if (!success && error) msg = [error localizedDescription];
		dispatch_semaphore_signal(sem);
	}];
	dispatch_semaphore_wait(sem, DISPATCH_TIME_FOREVER);
	if (!ok) *errOut = strdup(msg ? [msg UTF8String] : "authentication failed");
	return ok;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// Authenticate asks for Touch ID, or the account password when Touch ID is not available.
func Authenticate(reason string) error {
	cReason := C.CString(reason)
	defer C.free(unsafe.Pointer(cReason))
	var cErr *C.char
	if C.authenticate(cReason, &cErr) == 1 {
		return nil
	}
	defer C.free(unsafe.Pointer(cErr))
	return errors.New("authentication failed: " + C.GoString(cErr))
}
