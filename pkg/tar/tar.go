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

package tar

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ProtonMail/proton-bridge/v3/internal/platform"
	"github.com/sirupsen/logrus"
)

// maxFileSize limit the single file size after decompression is not larger than 1GB.
const maxFileSize = int64(1 * 1024 * 1024 * 1024) // 1 GB

// ErrFileTooLarge returned when decompressed file is too large.
var ErrFileTooLarge = errors.New("trying to decompress file larger than 1GB")

// ErrOutsideDir returned when an archive entry resolves outside the destination directory.
var ErrOutsideDir = errors.New("tar entry resolves outside of the destination directory")

type limitReader struct {
	r io.Reader
	n int64
}

// Read returns error if limit was exceeded. Inspired by io.LimitReader.Read
// implementation.
func (lr *limitReader) Read(p []byte) (n int, err error) {
	if lr.n <= 0 {
		return 0, ErrFileTooLarge
	}
	if int64(len(p)) > lr.n {
		p = p[0:lr.n]
	}
	n, err = lr.r.Read(p)
	lr.n -= int64(n)
	return
}

// UntarToDir decopmress and unarchive the files into directory.
func UntarToDir(r io.Reader, dir string) error {
	tr := tar.NewReader(r)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if header == nil {
			continue
		}

		target, err := entryPath(dir, header.Name)
		if err != nil {
			return err
		}

		switch {
		case header.Typeflag == tar.TypeSymlink:
			if err := checkLinkname(dir, target, header.Linkname); err != nil {
				return err
			}

			if err := os.Symlink(header.Linkname, target); err != nil {
				return err
			}

		case header.FileInfo().IsDir():
			if err := os.MkdirAll(target, header.FileInfo().Mode()); err != nil {
				return err
			}

		default:
			f, err := os.Create(filepath.Clean(target))
			if err != nil {
				return err
			}
			lr := &limitReader{r: tr, n: maxFileSize} // gosec G110
			if _, err := io.Copy(f, lr); err != nil {
				return err
			}
			if runtime.GOOS != platform.WINDOWS {
				if err := f.Chmod(header.FileInfo().Mode()); err != nil {
					return err
				}
			}
			if err := f.Close(); err != nil {
				logrus.WithError(err).Error("Failed to close file")
			}
		}
	}
}

// entryPath returns the path the given archive entry is extracted to. It fails
// if the entry does not stay within dir.
func entryPath(dir, name string) (string, error) {
	target := filepath.Join(dir, name)

	if !isInsideDir(dir, target) {
		return "", fmt.Errorf("%w: %q", ErrOutsideDir, name)
	}

	return target, nil
}

// checkLinkname fails if the symlink stored at target would resolve outside dir.
// Writing through such a link is how a later entry escapes the destination even
// when its own name stays within it.
func checkLinkname(dir, target, linkname string) error {
	resolved := linkname
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(filepath.Dir(target), resolved)
	}

	if !isInsideDir(dir, resolved) {
		return fmt.Errorf("%w: %q points to %q", ErrOutsideDir, target, linkname)
	}

	return nil
}

// isInsideDir reports whether path is dir itself or lies within it. Both paths
// are interpreted lexically; neither needs to exist.
func isInsideDir(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}

	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
