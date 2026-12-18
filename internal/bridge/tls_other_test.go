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

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ProtonMail/gluon/async"
	"github.com/ProtonMail/proton-bridge/v3/internal/certs"
	"github.com/ProtonMail/proton-bridge/v3/internal/vault"
	"github.com/stretchr/testify/require"
)

func TestMailCertificateCustomExport(t *testing.T) {
	dir := t.TempDir()
	v, corrupt, err := vault.New(dir, t.TempDir(), []byte("key"), async.NoopPanicHandler{})
	require.NoError(t, err)
	require.NoError(t, corrupt)

	b := &Bridge{vault: v}
	require.NoError(t, b.initTLS())
	original := v.GetCerts().Bridge

	cert, key, err := certs.GenerateWindowsTLSCertificate()
	require.NoError(t, err)

	certPath, keyPath := filepath.Join(dir, "custom.pem"), filepath.Join(dir, "key.pem")
	require.NoError(t, os.WriteFile(certPath, cert, 0o600))
	require.NoError(t, os.WriteFile(keyPath, key, 0o600))
	require.NoError(t, b.SetBridgeTLSCertPath(certPath, keyPath))

	exported, private := b.GetBridgeTLSCert()
	require.Equal(t, cert, exported)
	require.Equal(t, key, private)

	require.NoError(t, os.Remove(keyPath))

	exported, private = b.GetBridgeTLSCert()
	require.Equal(t, original.Cert, exported)
	require.Equal(t, original.Key, private)
}
