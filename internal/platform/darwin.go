//go:build darwin

package platform

/*
#include <errno.h>
#include <libproc.h>
#include <stdlib.h>
#include <string.h>
#include <sys/proc_info.h>
#include <sys/stat.h>
#include <sys/sysctl.h>
#include <unistd.h>

// pod_procargs reads KERN_PROCARGS2 for pid into buf. Returns the number of
// bytes written, or -1 with errno set.
static int pod_procargs(int pid, char *buf, size_t size) {
	int mib[3] = { CTL_KERN, KERN_PROCARGS2, pid };
	if (sysctl(mib, 3, buf, &size, NULL, 0) != 0) {
		return -1;
	}
	return (int)size;
}

// pod_argmax returns KERN_ARGMAX, or -1 with errno set.
static int pod_argmax(void) {
	int mib[2] = { CTL_KERN, KERN_ARGMAX };
	int argmax = 0;
	size_t size = sizeof(argmax);
	if (sysctl(mib, 2, &argmax, &size, NULL, 0) != 0) {
		return -1;
	}
	return argmax;
}

static const char *pod_devname(uint32_t dev) {
	return devname((dev_t)dev, S_IFCHR);
}

typedef struct {
	int pid, ppid, pgid, uid, flag;
	uint32_t tdev;
	int64_t start_sec, start_usec;
	char comm[MAXCOMLEN + 1];
} pod_kinfo_t;

// pod_kinfo reads the kinfo_proc record of pid (the source ps(1) uses), which
// the kernel discloses for processes of every user. Returns 1 on success,
// 0 if the process does not exist, or -1 with errno set.
static int pod_kinfo(int pid, pod_kinfo_t *out) {
	struct kinfo_proc kp;
	size_t size = sizeof(kp);
	int mib[4] = { CTL_KERN, KERN_PROC, KERN_PROC_PID, pid };
	if (sysctl(mib, 4, &kp, &size, NULL, 0) != 0) {
		return -1;
	}
	if (size == 0) {
		return 0;
	}
	out->pid = kp.kp_proc.p_pid;
	out->ppid = kp.kp_eproc.e_ppid;
	out->pgid = kp.kp_eproc.e_pgid;
	out->uid = kp.kp_eproc.e_ucred.cr_uid;
	out->flag = kp.kp_proc.p_flag;
	out->tdev = (uint32_t)kp.kp_eproc.e_tdev;
	out->start_sec = kp.kp_proc.p_starttime.tv_sec;
	out->start_usec = kp.kp_proc.p_starttime.tv_usec;
	memcpy(out->comm, kp.kp_proc.p_comm, sizeof(out->comm));
	out->comm[MAXCOMLEN] = 0;
	return 1;
}
*/
import "C"

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"github.com/Zayan-Mohamed/pod/internal/process"
)

// Darwin inspects processes through libproc and sysctl. It never invokes
// external commands.
type Darwin struct {
	argmax int
}

// New returns the inspector for the current platform.
func New() (Inspector, error) {
	n, err := C.pod_argmax()
	if n <= 0 {
		return nil, fmt.Errorf("read kern.argmax: %w", err)
	}
	return &Darwin{argmax: int(n)}, nil
}

// ListPIDs implements Inspector.
func (d *Darwin) ListPIDs(ctx context.Context) ([]int, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// The first call reports the buffer size needed; processes may start
	// between the two calls, so leave headroom.
	need, err := C.proc_listpids(C.PROC_ALL_PIDS, 0, nil, 0)
	if need <= 0 {
		return nil, fmt.Errorf("list processes: %w", errnoOr(err))
	}
	buf := make([]C.int, int(need)/C.sizeof_int+256)
	n, err := C.proc_listpids(C.PROC_ALL_PIDS, 0, unsafe.Pointer(&buf[0]), C.int(len(buf)*C.sizeof_int))
	if n <= 0 {
		return nil, fmt.Errorf("list processes: %w", errnoOr(err))
	}
	count := int(n) / C.sizeof_int
	pids := make([]int, 0, count)
	for _, p := range buf[:count] {
		// proc_listpids may leave unused zero slots; PID 0 (kernel_task) is
		// reported at most once and is never useful to POD.
		if p > 0 {
			pids = append(pids, int(p))
		}
	}
	return pids, nil
}

// Process implements Inspector.
func (d *Darwin) Process(pid int) (process.Process, error) {
	if pid <= 0 {
		return process.Process{}, fmt.Errorf("pid %d: %w", pid, process.ErrNotFound)
	}
	p, err := bsdInfo(pid)
	if err != nil {
		return process.Process{}, err
	}

	if exe, err := pidPath(pid); err != nil {
		p.MarkUnavailable(process.FieldExecutable, reason(err))
	} else {
		p.Executable = exe
	}

	if cwd, err := workingDir(pid); err != nil {
		p.MarkUnavailable(process.FieldWorkingDir, reason(err))
	} else {
		p.WorkingDir = cwd
	}

	if args, err := d.args(pid); err != nil {
		p.MarkUnavailable(process.FieldArgs, reason(err))
	} else {
		p.Args = args
	}

	if sid, err := C.getsid(C.pid_t(pid)); sid < 0 {
		p.MarkUnavailable(process.FieldSessionID, reason(mapErrno(err)))
	} else {
		p.SessionID = int(sid)
	}
	return p, nil
}

// bsdInfo reads the core identity of pid. libproc refuses the full record for
// some processes (e.g. root-owned ones); kinfo_proc via sysctl is then used,
// which carries the same identity fields with a shorter name.
func bsdInfo(pid int) (process.Process, error) {
	var info C.struct_proc_bsdinfo
	n, err := C.proc_pidinfo(C.int(pid), C.PROC_PIDTBSDINFO, 0, unsafe.Pointer(&info), C.sizeof_struct_proc_bsdinfo)
	if n == C.sizeof_struct_proc_bsdinfo {
		p := process.Process{
			PID:          int(info.pbi_pid),
			PPID:         int(info.pbi_ppid),
			ProcessGroup: int(info.pbi_pgid),
			UID:          int(info.pbi_uid),
			Name:         cString(info.pbi_name[:]),
			StartTime:    time.Unix(int64(info.pbi_start_tvsec), int64(info.pbi_start_tvusec)*1000),
		}
		if p.Name == "" {
			p.Name = cString(info.pbi_comm[:])
		}
		setTerminal(&p, info.pbi_flags&C.PROC_FLAG_CONTROLT != 0, uint32(info.e_tdev))
		return p, nil
	}
	if libprocErr := mapErrno(err); errors.Is(libprocErr, process.ErrNotFound) {
		return process.Process{}, fmt.Errorf("pid %d: %w", pid, libprocErr)
	}

	var kp C.pod_kinfo_t
	switch rc, err := C.pod_kinfo(C.int(pid), &kp); rc {
	case 0:
		return process.Process{}, fmt.Errorf("pid %d: %w", pid, process.ErrNotFound)
	case -1:
		return process.Process{}, fmt.Errorf("pid %d: %w", pid, mapErrno(err))
	}
	p := process.Process{
		PID:          int(kp.pid),
		PPID:         int(kp.ppid),
		ProcessGroup: int(kp.pgid),
		UID:          int(kp.uid),
		Name:         cString(kp.comm[:]),
		StartTime:    time.Unix(int64(kp.start_sec), int64(kp.start_usec)*1000),
	}
	setTerminal(&p, kp.flag&C.P_CONTROLT != 0, uint32(kp.tdev))
	return p, nil
}

func setTerminal(p *process.Process, hasControllingTTY bool, tdev uint32) {
	const nodev = ^uint32(0)
	if !hasControllingTTY || tdev == nodev {
		return
	}
	if name := C.pod_devname(C.uint32_t(tdev)); name != nil {
		p.Terminal = C.GoString(name)
	} else {
		p.MarkUnavailable(process.FieldTerminal, "device name not found")
	}
}

func pidPath(pid int) (string, error) {
	buf := make([]C.char, C.PROC_PIDPATHINFO_MAXSIZE)
	n, err := C.proc_pidpath(C.int(pid), unsafe.Pointer(&buf[0]), C.uint32_t(len(buf)))
	if n <= 0 {
		return "", mapErrno(err)
	}
	return C.GoStringN(&buf[0], n), nil
}

func workingDir(pid int) (string, error) {
	var info C.struct_proc_vnodepathinfo
	n, err := C.proc_pidinfo(C.int(pid), C.PROC_PIDVNODEPATHINFO, 0, unsafe.Pointer(&info), C.sizeof_struct_proc_vnodepathinfo)
	if n != C.sizeof_struct_proc_vnodepathinfo {
		return "", mapErrno(err)
	}
	cwd := cString(info.pvi_cdir.vip_path[:])
	if cwd == "" {
		return "", errors.New("not reported")
	}
	return cwd, nil
}

// args returns the process arguments (argv). KERN_PROCARGS2 also contains the
// environment after argv; it is deliberately never parsed.
func (d *Darwin) args(pid int) ([]string, error) {
	buf := make([]byte, d.argmax)
	n, err := C.pod_procargs(C.int(pid), (*C.char)(unsafe.Pointer(&buf[0])), C.size_t(len(buf)))
	if n < 0 {
		// The kernel answers EINVAL for processes the caller may not read
		// (another user's or a protected process), not EPERM.
		if errors.Is(err, syscall.EINVAL) {
			return nil, process.ErrPermission
		}
		return nil, mapErrno(err)
	}
	return parseProcArgs(buf[:n])
}

// parseProcArgs parses a KERN_PROCARGS2 buffer:
// int32 argc | exec path NUL | NUL padding | argv[0] NUL ... argv[argc-1] NUL | env...
func parseProcArgs(b []byte) ([]string, error) {
	if len(b) < 4 {
		return nil, errors.New("argument buffer too short")
	}
	argc := int(int32(binary.NativeEndian.Uint32(b[:4])))
	b = b[4:]
	if argc < 0 {
		return nil, errors.New("invalid argument count")
	}
	// Skip the executable path and the NUL padding after it.
	i := 0
	for i < len(b) && b[i] != 0 {
		i++
	}
	for i < len(b) && b[i] == 0 {
		i++
	}
	args := make([]string, 0, argc)
	for len(args) < argc && i < len(b) {
		start := i
		for i < len(b) && b[i] != 0 {
			i++
		}
		args = append(args, string(b[start:i]))
		i++ // skip NUL
	}
	if len(args) != argc {
		return nil, errors.New("argument buffer truncated")
	}
	return args, nil
}

// cString converts a fixed-size C char array that may lack a terminating NUL.
func cString(b []C.char) string {
	bs := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(b))), len(b))
	for i, c := range bs {
		if c == 0 {
			return string(bs[:i])
		}
	}
	return string(bs)
}

// mapErrno converts an errno from libproc/sysctl into POD's sentinel errors.
func mapErrno(err error) error {
	switch {
	case errors.Is(err, syscall.ESRCH):
		return process.ErrNotFound
	case errors.Is(err, syscall.EPERM), errors.Is(err, syscall.EACCES):
		return process.ErrPermission
	}
	return errnoOr(err)
}

// errnoOr returns err, or a generic error when the call failed without setting errno.
func errnoOr(err error) error {
	if err == nil || errors.Is(err, syscall.Errno(0)) {
		return errors.New("no data returned by the kernel")
	}
	return err
}

// reason renders an error as a short, user-facing explanation.
func reason(err error) string {
	switch {
	case errors.Is(err, process.ErrPermission):
		return "permission denied"
	case errors.Is(err, process.ErrNotFound):
		return "process exited"
	}
	return err.Error()
}
