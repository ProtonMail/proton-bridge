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

//go:build !windows

package bridge

import "github.com/ProtonMail/proton-bridge/v3/internal/vault"

func (bridge *Bridge) defaultCertificate(pair vault.Cert) (vault.Cert, error) { return pair, nil }

func (bridge *Bridge) GetBridgeTLSCert() ([]byte, []byte) {
	settings := bridge.vault.GetCerts()
	if pair, ok := customCertificate(settings); ok {
		return pair.Cert, pair.Key
	}
	return settings.Bridge.Cert, settings.Bridge.Key
}

func (bridge *Bridge) installTLSCertificate(install func([]byte) error) error {
	cert, _ := bridge.GetBridgeTLSCert()
	return install(cert)
}
