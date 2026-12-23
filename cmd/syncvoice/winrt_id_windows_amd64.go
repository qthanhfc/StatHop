package main

import (
	"crypto/sha1"
	"encoding/binary"

	"golang.org/x/sys/windows"
)

// asyncOperationID computes the interface ID of IAsyncOperation<T>. WinRT derives
// the IDs of generic interfaces from the signature of their type argument.
func asyncOperationID(argument string) windows.GUID {
	namespace := []byte{0x11, 0xf4, 0x7a, 0xd5, 0x7b, 0x73, 0x42, 0xc0, 0xab, 0xae, 0x87, 0x8b, 0x1e, 0x16, 0xad, 0xee}
	sum := sha1.Sum(append(namespace, "pinterface({9fc2b0bb-e446-44e2-aa61-9cab8f636af2};"+argument+")"...))
	id := windows.GUID{Data1: binary.BigEndian.Uint32(sum[:]), Data2: binary.BigEndian.Uint16(sum[4:]), Data3: binary.BigEndian.Uint16(sum[6:])}
	id.Data3 = id.Data3&0x0fff | 0x5000
	copy(id.Data4[:], sum[8:16])
	id.Data4[0] = id.Data4[0]&0x3f | 0x80
	return id
}
