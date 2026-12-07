//go:build gowtqa && darwin

package qa

import (
	"encoding/binary"
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Mach and libproc have no stable syscall numbers, so the figures come from libSystem the way a C
// program reads them: task_info for the footprint, proc_pidinfo for the open descriptors.
var (
	machTaskInfo func(task uint32, flavor int32, info unsafe.Pointer, count *uint32) int32
	procPIDInfo  func(pid, flavor int32, arg uint64, buf unsafe.Pointer, size int32) int32
	machTaskSelf uintptr
)

const (
	taskVMInfo     = 22 // TASK_VM_INFO; mach_task_basic_info carries resident_size but no phys_footprint
	procPIDListFDs = 1  // PROC_PIDLISTFDS
	procFDInfoSize = 8  // sizeof(struct proc_fdinfo): the descriptor and its type

	// vmInfoFootprint is offsetof(task_vm_info_data_t, phys_footprint) in mach/task_info.h: three
	// revisions of ledger figures come before it, and count counts 4-byte words of what the kernel filled.
	vmInfoFootprint     = 144
	vmInfoFootprintWord = vmInfoFootprint/4 + 2
)

func init() {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return // no figures rather than no app
	}
	purego.RegisterLibFunc(&machTaskInfo, lib, "task_info")
	purego.RegisterLibFunc(&procPIDInfo, lib, "proc_pidinfo")
	machTaskSelf, _ = purego.Dlsym(lib, "mach_task_self_")
}

// native reads phys_footprint and the number of open descriptors; nil for the one it could not read.
func native() (footprint *uint64, handles *int) { return darwinFootprint(), darwinHandles() }

// darwinFootprint returns phys_footprint: what the task occupies in memory, compressed pages and all,
// the figure Activity Monitor shows. It is not resident_size: a page the system compressed is still part
// of the footprint and no longer resident.
func darwinFootprint() *uint64 {
	if machTaskInfo == nil || machTaskSelf == 0 {
		return nil
	}
	var info [512]byte
	count := uint32(len(info) / 4)
	if machTaskInfo(*(*uint32)(deref(machTaskSelf)), taskVMInfo, unsafe.Pointer(&info[0]), &count) != 0 || count < vmInfoFootprintWord {
		return nil // an OS that predates the revision with the footprint in it
	}
	v := binary.LittleEndian.Uint64(info[vmInfoFootprint:])
	return &v
}

// darwinHandles counts the descriptors the app has open, files and sockets alike. libproc needs the
// size of the list before the list itself, and the app may open a few more in between.
func darwinHandles() *int {
	if procPIDInfo == nil {
		return nil
	}
	pid := int32(os.Getpid())
	n := procPIDInfo(pid, procPIDListFDs, 0, nil, 0)
	if n <= 0 {
		return nil
	}
	buf := make([]byte, int(n)+int(n)/8+16)
	got := procPIDInfo(pid, procPIDListFDs, 0, unsafe.Pointer(&buf[0]), int32(len(buf)))
	if got <= 0 {
		return nil
	}
	v := int(got) / procFDInfoSize
	return &v
}

// deref turns the address of a symbol into a pointer; go vet cannot tell it is not Go memory.
func deref(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }
