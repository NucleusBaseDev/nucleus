//go:build linux

package main

import (
	"golang.org/x/sys/unix"
	"net"
)

func controlPeerUID(conn *net.UnixConn) (uint32, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var uid uint32
	var peerErr error
	if err := raw.Control(func(fd uintptr) {
		var cred *unix.Ucred
		cred, peerErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if peerErr == nil {
			uid = cred.Uid
		}
	}); err != nil {
		return 0, err
	}
	return uid, peerErr
}
