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
// along with Proton Mail Bridge.  If not, see <https://www.gnu.org/licenses/>.

package tar

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ProtonMail/proton-bridge/v3/internal/platform"
	"github.com/stretchr/testify/require"
)

type entry struct {
	name     string
	linkname string
	data     string
	typeflag byte
}

func makeArchive(t *testing.T, entries ...entry) *bytes.Buffer {
	var buf bytes.Buffer

	tw := tar.NewWriter(&buf)

	for _, e := range entries {
		typeflag := e.typeflag
		if typeflag == 0 {
			typeflag = tar.TypeReg
		}

		require.NoError(t, tw.WriteHeader(&tar.Header{
			Name:     e.name,
			Linkname: e.linkname,
			Typeflag: typeflag,
			Mode:     0o700,
			Size:     int64(len(e.data)),
		}))

		_, err := tw.Write([]byte(e.data))
		require.NoError(t, err)
	}

	require.NoError(t, tw.Close())

	return &buf
}

func TestUntarToDirExtractsEntries(t *testing.T) {
	dir := t.TempDir()

	archive := makeArchive(t,
		entry{name: "sub", typeflag: tar.TypeDir},
		entry{name: "sub/file", data: "content"},
		entry{name: "sub/link", linkname: "file", typeflag: tar.TypeSymlink},
	)

	require.NoError(t, UntarToDir(archive, dir))

	data, err := os.ReadFile(filepath.Join(dir, "sub", "file"))
	require.NoError(t, err)
	require.Equal(t, "content", string(data))

	linked, err := os.Readlink(filepath.Join(dir, "sub", "link"))
	require.NoError(t, err)
	require.Equal(t, "file", linked)
}

func TestUntarToDirRejectsEntryOutsideDir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "dest")
	require.NoError(t, os.MkdirAll(dir, 0o700))

	archive := makeArchive(t, entry{name: "../escaped", data: "escaped"})

	require.ErrorIs(t, UntarToDir(archive, dir), ErrOutsideDir)
	require.NoFileExists(t, filepath.Join(root, "escaped"))
}

func TestUntarToDirRejectsSymlinkOutsideDir(t *testing.T) {
	if runtime.GOOS == platform.WINDOWS {
		t.Skip("symlink creation requires extra privileges on Windows")
	}

	root := t.TempDir()
	dir := filepath.Join(root, "dest")
	require.NoError(t, os.MkdirAll(dir, 0o700))

	// The link name stays inside dir, so only the link target reveals the escape.
	// Without the target check the following entry is written through the link.
	archive := makeArchive(t,
		entry{name: "link", linkname: "..", typeflag: tar.TypeSymlink},
		entry{name: "link/escaped", data: "escaped"},
	)

	require.ErrorIs(t, UntarToDir(archive, dir), ErrOutsideDir)
	require.NoFileExists(t, filepath.Join(root, "escaped"))
}

func TestUntarToDirRejectsAbsoluteSymlink(t *testing.T) {
	if runtime.GOOS == platform.WINDOWS {
		t.Skip("symlink creation requires extra privileges on Windows")
	}

	root := t.TempDir()
	dir := filepath.Join(root, "dest")
	require.NoError(t, os.MkdirAll(dir, 0o700))

	outside := t.TempDir()

	archive := makeArchive(t,
		entry{name: "link", linkname: outside, typeflag: tar.TypeSymlink},
		entry{name: "link/escaped", data: "escaped"},
	)

	require.ErrorIs(t, UntarToDir(archive, dir), ErrOutsideDir)
	require.NoFileExists(t, filepath.Join(outside, "escaped"))
}
