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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProtectedFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tls.dat")

	for _, plaintext := range [][]byte{[]byte("bridge test TLS identity"), []byte("replacement bridge test TLS identity")} {
		require.NoError(t, writeProtectedFile(path, plaintext))

		ciphertext, err := os.ReadFile(path)
		require.NoError(t, err)
		require.False(t, bytes.Contains(ciphertext, plaintext))

		decoded, err := readProtectedFile(path)
		require.NoError(t, err)
		require.Equal(t, plaintext, decoded)
	}
}

func TestReadProtectedFileRejectsInvalidData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tls.dat")

	decoded, err := readProtectedFile(path)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.Nil(t, decoded)

	require.NoError(t, writeProtectedFile(path, []byte("bridge test TLS identity")))

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	altered := bytes.Clone(data)
	altered[len(altered)-1] ^= 1

	for name, damaged := range map[string][]byte{
		"checksum only":    data[:sha256.Size],
		"missing checksum": data[sha256.Size:],
		"truncated":        data[:len(data)/2],
		"altered":          altered,
	} {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(path, damaged, 0o600))

			decoded, err := readProtectedFile(path)
			require.ErrorIs(t, err, errCorruptIdentity)
			require.Nil(t, decoded)
		})
	}
}

func TestWindowsMailPreservesIdentityOnDPAPIFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tls.dat")
	b := openMailBridge(t, t.TempDir(), path)

	ciphertext := []byte("invalid DPAPI blob")
	checksum := sha256.Sum256(ciphertext)
	data := append(checksum[:], ciphertext...)
	require.NoError(t, os.WriteFile(path, data, 0o600))

	require.ErrorContains(t, b.initTLS(), "unprotect data for the current Windows user")

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, data, after)
	require.NoError(t, b.vault.Close())
}
