// Copyright (c) 2026 Proton AG
//
// This file is part of Proton Mail Bridge.
//
// Proton Mail Bridge is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// Proton Mail Bridge is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with Proton Mail Bridge. If not, see <https://www.gnu.org/licenses/>.

package bridge

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"unsafe"

	"github.com/ProtonMail/proton-bridge/v3/pkg/atomicfile"
	"golang.org/x/sys/windows"
)

func writeProtectedFile(path string, plaintext []byte) error {
	size := uint64(len(plaintext)) + sha256.Size
	if size > math.MaxUint32 || size > math.MaxInt {
		return errors.New("data exceeds Windows data protection size limit")
	}

	checksum := sha256.Sum256(plaintext)
	checkedData := append(checksum[:], plaintext...)
	defer clear(checkedData)

	input := windows.DataBlob{Size: uint32(size), Data: &checkedData[0]}
	var output windows.DataBlob
	if err := windows.CryptProtectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output); err != nil {
		return fmt.Errorf("protect data for the current Windows user: %w", err)
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(output.Data))) }() //nolint:gosec // DPAPI allocates the buffer with LocalAlloc.

	ciphertext := unsafe.Slice(output.Data, output.Size) //nolint:gosec // DPAPI supplies the buffer size.
	outerChecksum := sha256.Sum256(ciphertext)

	return atomicfile.WriteFile(path, append(outerChecksum[:], ciphertext...))
}

func readProtectedFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path) //nolint:gosec // Bridge controls the protected file path.
	if err != nil {
		return nil, err
	}

	if len(data) <= sha256.Size {
		return nil, fmt.Errorf("%w: protected data is truncated", errCorruptIdentity)
	}

	ciphertext := data[sha256.Size:]
	size := uint64(len(ciphertext))
	if size > math.MaxUint32 {
		return nil, fmt.Errorf("%w: protected data has an invalid length", errCorruptIdentity)
	}

	// DPAPI errors alone cannot distinguish file corruption from an unavailable key.
	outerChecksum := sha256.Sum256(ciphertext)
	if !bytes.Equal(outerChecksum[:], data[:sha256.Size]) {
		return nil, fmt.Errorf("%w: ciphertext checksum mismatch", errCorruptIdentity)
	}

	input := windows.DataBlob{Size: uint32(size), Data: &ciphertext[0]}
	var output windows.DataBlob
	err = windows.CryptUnprotectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	runtime.KeepAlive(ciphertext)
	if err != nil {
		return nil, fmt.Errorf("unprotect data for the current Windows user: %w", err)
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(output.Data))) }() //nolint:gosec // DPAPI allocates the buffer with LocalAlloc.

	checkedData := unsafe.Slice(output.Data, output.Size) //nolint:gosec // DPAPI supplies the buffer size.
	defer clear(checkedData)
	if len(checkedData) < sha256.Size {
		return nil, fmt.Errorf("%w: protected data has no integrity checksum", errCorruptIdentity)
	}
	plaintext := checkedData[sha256.Size:]
	checksum := sha256.Sum256(plaintext)
	if !bytes.Equal(checksum[:], checkedData[:sha256.Size]) {
		return nil, fmt.Errorf("%w: protected data integrity check failed", errCorruptIdentity)
	}
	return bytes.Clone(plaintext), nil
}
