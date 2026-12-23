package main

import "encoding/binary"

// listenerOwnedBy scans a GetExtendedTcpTable TCP_TABLE_OWNER_PID_LISTENER
// AF_INET table for 127.0.0.1:port held by pid. ok is false when the table
// is malformed. The tray uses it to tell whether the session worker, and
// not another program, listens on the local SOCKS5 port.
func listenerOwnedBy(table []byte, port int, pid uint32) (owned, ok bool) {
	if len(table) < 4 || port <= 0 || port > 65535 || pid == 0 {
		return false, false
	}
	const rowSize = 24
	count := binary.LittleEndian.Uint32(table)
	if uint64(count) > uint64(len(table)-4)/rowSize {
		return false, false
	}
	for i := 0; i < int(count); i++ {
		row := table[4+i*rowSize:]
		// dwState 2 is MIB_TCP_STATE_LISTEN. Address and port are in network order.
		if binary.LittleEndian.Uint32(row) != 2 || row[4] != 127 || row[5] != 0 || row[6] != 0 || row[7] != 1 || int(binary.BigEndian.Uint16(row[8:])) != port {
			continue
		}
		if binary.LittleEndian.Uint32(row[20:]) == pid {
			return true, true
		}
	}
	return false, true
}
