//go:build darwin

package platform

/*
#include <arpa/inet.h>
#include <errno.h>
#include <libproc.h>
#include <string.h>
#include <sys/proc_info.h>

typedef struct {
	int vflag;
	int lport;
	unsigned char laddr[16];
} pod_listen_t;

// pod_tcp_listen inspects one socket descriptor of pid.
// Returns 1 and fills out if it is a listening TCP socket, 0 if it is any
// other socket, or -1 with errno set if it could not be read.
static int pod_tcp_listen(int pid, int fd, pod_listen_t *out) {
	struct socket_fdinfo si;
	int n = proc_pidfdinfo(pid, fd, PROC_PIDFDSOCKETINFO, &si, sizeof(si));
	if (n != (int)sizeof(si)) {
		return -1;
	}
	if (si.psi.soi_kind != SOCKINFO_TCP) {
		return 0;
	}
	struct tcp_sockinfo *t = &si.psi.soi_proto.pri_tcp;
	if (t->tcpsi_state != TSI_S_LISTEN) {
		return 0;
	}
	struct in_sockinfo *in = &t->tcpsi_ini;
	out->vflag = in->insi_vflag;
	out->lport = ntohs((unsigned short)in->insi_lport);
	memset(out->laddr, 0, sizeof(out->laddr));
	if (in->insi_vflag & INI_IPV6) {
		memcpy(out->laddr, &in->insi_laddr.ina_6, 16);
	} else {
		memcpy(out->laddr, &in->insi_laddr.ina_46.i46a_addr4, 4);
	}
	return 1;
}
*/
import "C"

import (
	"fmt"
	"net/netip"
	"unsafe"

	"github.com/Zayan-Mohamed/pod/internal/process"
)

// ListeningPorts implements Inspector.
func (d *Darwin) ListeningPorts(pid int) ([]process.ListeningPort, error) {
	fds, err := listFDs(pid)
	if err != nil {
		return nil, fmt.Errorf("list descriptors of pid %d: %w", pid, err)
	}
	var ports []process.ListeningPort
	seen := make(map[process.ListeningPort]bool)
	for _, fd := range fds {
		if fd.proc_fdtype != C.PROX_FDTYPE_SOCKET {
			continue
		}
		var out C.pod_listen_t
		// A failure here means the descriptor was closed after listing
		// (EBADF) or the process exited; either way there is no socket to report.
		if C.pod_tcp_listen(C.int(pid), C.int(fd.proc_fd), &out) != 1 {
			continue
		}
		lp := process.ListeningPort{PID: pid, Port: int(out.lport)}
		raw := C.GoBytes(unsafe.Pointer(&out.laddr[0]), 16)
		switch {
		case out.vflag&C.INI_IPV6 != 0:
			lp.Protocol = "tcp6"
			if out.vflag&C.INI_IPV4 != 0 {
				lp.Protocol = "tcp46"
			}
			lp.Address = netip.AddrFrom16([16]byte(raw)).String()
		default:
			lp.Protocol = "tcp4"
			lp.Address = netip.AddrFrom4([4]byte(raw[:4])).String()
		}
		// Duplicate descriptors (dup/fork) refer to the same socket.
		if !seen[lp] {
			seen[lp] = true
			ports = append(ports, lp)
		}
	}
	return ports, nil
}

func listFDs(pid int) ([]C.struct_proc_fdinfo, error) {
	need, err := C.proc_pidinfo(C.int(pid), C.PROC_PIDLISTFDS, 0, nil, 0)
	if need <= 0 {
		return nil, mapErrno(err)
	}
	const size = C.sizeof_struct_proc_fdinfo
	// Leave headroom for descriptors opened between the two calls.
	buf := make([]C.struct_proc_fdinfo, int(need)/size+32)
	n, err := C.proc_pidinfo(C.int(pid), C.PROC_PIDLISTFDS, 0, unsafe.Pointer(&buf[0]), C.int(len(buf)*size))
	if n <= 0 {
		return nil, mapErrno(err)
	}
	return buf[:int(n)/size], nil
}
