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

package bridge

import (
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/ProtonMail/proton-bridge/v3/internal/platform"
	"github.com/stretchr/testify/require"
)

func TestWindowsCertificateMigrationUpgrade(t *testing.T) {
	for _, tc := range []struct {
		name, goos, previous, current string
		firstStart, want              bool
	}{
		{"fresh install", platform.WINDOWS, "0.0.0", "3.27.3", true, false},
		{"first start", platform.WINDOWS, "3.27.2", "3.27.3", true, false},
		{"missing version", platform.WINDOWS, "0.0.0", "3.27.3", false, false},
		{"previous release", platform.WINDOWS, "3.27.1", "3.27.3", false, true},
		{"hotfix", platform.WINDOWS, "3.27.2", "3.27.3", false, true},
		{"direct upgrade", platform.WINDOWS, "3.27.2+git", "3.28.0", false, true},
		{"before hotfix", platform.WINDOWS, "3.27.2", "3.27.3-beta.1", false, false},
		{"restart", platform.WINDOWS, "3.27.3", "3.27.3", false, false},
		{"already migrated", platform.WINDOWS, "3.27.3", "3.28.0", false, false},
		{"other platform", platform.MACOS, "3.27.2", "3.27.3", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous := semver.MustParse(tc.previous)
			current := semver.MustParse(tc.current)

			require.Equal(t, tc.want, isWindowsCertificateMigrationUpgrade(tc.goos, tc.firstStart, previous, current))
		})
	}
}
