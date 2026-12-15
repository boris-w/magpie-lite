//go:build darwin && cgo

package dirent

/*
#cgo LDFLAGS: -framework CoreServices
#include <CoreServices/CoreServices.h>
#include <dispatch/dispatch.h>
#include <stdlib.h>

extern void direntHeard(size_t n, char **paths, FSEventStreamEventFlags *flags);

static void direntCallback(ConstFSEventStreamRef s, void *info, size_t n, void *paths,
	const FSEventStreamEventFlags flags[], const FSEventStreamEventId ids[]) {
	direntHeard(n, (char **)paths, (FSEventStreamEventFlags *)flags);
}

static dispatch_queue_t direntQueue;
static FSEventStreamRef direntStream;

static int direntStart(char **paths, int n) {
	if (direntStream != NULL) {
		FSEventStreamStop(direntStream);
		FSEventStreamInvalidate(direntStream);
		FSEventStreamRelease(direntStream);
		direntStream = NULL;
	}
	if (direntQueue == NULL) {
		direntQueue = dispatch_queue_create("magpie.dirent", DISPATCH_QUEUE_SERIAL);
	}
	CFMutableArrayRef list = CFArrayCreateMutable(NULL, n, &kCFTypeArrayCallBacks);
	for (int i = 0; i < n; i++) {
		CFStringRef p = CFStringCreateWithCString(NULL, paths[i], kCFStringEncodingUTF8);
		if (p == NULL) {
			CFRelease(list);
			return 0;
		}
		CFArrayAppendValue(list, p);
		CFRelease(p);
	}
	// no kFSEventStreamCreateFlagWatchRoot: with it, files other code
	// had open in the same process came back EBADF (#6368, #6785; 916
	// in ~1M operations on macOS 15 and 26 CI, none without it). WatchSince
	// checks the roots itself.
	FSEventStreamRef s = FSEventStreamCreate(NULL, direntCallback, NULL, list,
		kFSEventStreamEventIdSinceNow, 0.01, kFSEventStreamCreateFlagNoDefer);
	CFRelease(list);
	if (s == NULL) {
		return 0;
	}
	FSEventStreamSetDispatchQueue(s, direntQueue);
	if (!FSEventStreamStart(s)) {
		FSEventStreamInvalidate(s);
		FSEventStreamRelease(s);
		return 0;
	}
	direntStream = s;
	return 1;
}
*/
import "C"

import (
	"strings"
	"unsafe"
)

// FSEvents' flags that say a folder's word can't be taken alone: events
// were dropped or merged, a volume came or went.
const heardAll = C.kFSEventStreamEventFlagMustScanSubDirs |
	C.kFSEventStreamEventFlagUserDropped |
	C.kFSEventStreamEventFlagKernelDropped |
	C.kFSEventStreamEventFlagEventIdsWrapped |
	C.kFSEventStreamEventFlagMount |
	C.kFSEventStreamEventFlagUnmount

//export direntHeard
func direntHeard(n C.size_t, paths **C.char, flags *C.FSEventStreamEventFlags) {
	ps := unsafe.Slice(paths, int(n))
	fs := unsafe.Slice(flags, int(n))
	dirs := make([]string, 0, len(ps))
	all := false
	for i, p := range ps {
		if fs[i]&heardAll != 0 {
			all = true
		}
		dirs = append(dirs, strings.TrimSuffix(C.GoString(p), "/"))
	}
	heard(dirs, all)
}
