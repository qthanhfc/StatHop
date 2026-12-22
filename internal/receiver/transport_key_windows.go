package receiver

import "syncvoice/internal/winuser"

func protectLANKey(data []byte) ([]byte, error)   { return winuser.Protect(data) }
func unprotectLANKey(data []byte) ([]byte, error) { return winuser.Unprotect(data) }
