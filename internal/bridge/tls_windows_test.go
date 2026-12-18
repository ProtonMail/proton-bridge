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
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/ProtonMail/gluon/async"
	"github.com/ProtonMail/proton-bridge/v3/internal/certs"
	"github.com/ProtonMail/proton-bridge/v3/internal/unleash"
	"github.com/ProtonMail/proton-bridge/v3/internal/vault"
	"github.com/stretchr/testify/require"
)

type mailLocator struct {
	Locator
	path string
}

func (l mailLocator) GetMailTLSPath() string { return l.path }

func openMailBridge(t *testing.T, dir, path string) *Bridge {
	t.Helper()

	v, corrupt, err := vault.New(dir, t.TempDir(), []byte("vault key"), async.NoopPanicHandler{})
	require.NoError(t, err)
	require.NoError(t, corrupt)

	b := &Bridge{vault: v, locator: mailLocator{path: path}}
	require.NoError(t, b.initTLS())

	return b
}

func TestWindowsMailIdentitySurvivesVaultReset(t *testing.T) {
	dir, path := t.TempDir(), filepath.Join(t.TempDir(), "tls.dat")
	b := openMailBridge(t, dir, path)
	cert, _ := b.GetBridgeTLSCert()

	require.NoError(t, b.vault.Reset(t.TempDir()))
	require.NoError(t, b.vault.Close())

	for _, vaultDir := range []string{dir, t.TempDir()} {
		b := openMailBridge(t, vaultDir, path)

		active, _ := b.GetBridgeTLSCert()
		require.Equal(t, cert, active)

		require.NoError(t, b.vault.Close())
	}
}

func TestWindowsMailListenerCertificate(t *testing.T) {
	b := openMailBridge(t, t.TempDir(), filepath.Join(t.TempDir(), "tls.dat"))

	cert, key := b.GetBridgeTLSCert()
	require.Nil(t, key)
	require.NoError(t, certs.ValidateWindowsTLSCertificate(cert))
	require.NotEqual(t, b.vault.GetCerts().Bridge.Cert, cert)

	block, _ := pem.Decode(cert)
	require.Equal(t, block.Bytes, (&bridgeIMAPSettings{b: b}).TLSConfig().Certificates[0].Certificate[0])
	require.Equal(t, block.Bytes, (&bridgeSMTPSettings{b: b}).TLSConfig().Certificates[0].Certificate[0])
}

func TestWindowsMailInstallAfterCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tls.dat")
	b := openMailBridge(t, t.TempDir(), path)
	cert, _ := b.GetBridgeTLSCert()

	before, err := os.ReadFile(path)
	require.NoError(t, err)

	installErr := certs.ErrUserCanceledCertificateInstall
	installer := func(got []byte) error {
		require.Equal(t, cert, got)
		return installErr
	}

	require.ErrorIs(t, b.installTLSCertificate(installer), certs.ErrUserCanceledCertificateInstall)

	installErr = errors.New("trust verification failed")
	require.ErrorIs(t, b.installTLSCertificate(installer), installErr)

	installErr = nil
	require.NoError(t, b.installTLSCertificate(installer))

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, before, after)
}

func TestWindowsMailMissingIdentity(t *testing.T) {
	dir, path := t.TempDir(), filepath.Join(t.TempDir(), "tls.dat")
	b := openMailBridge(t, dir, path)

	original, _ := b.GetBridgeTLSCert()
	require.NoError(t, certs.ValidateWindowsTLSCertificate(original))
	require.NoError(t, b.vault.Close())

	require.NoError(t, os.Remove(path))

	b = openMailBridge(t, dir, path)
	replacement, _ := b.GetBridgeTLSCert()
	require.NotEqual(t, original, replacement)
	require.NoError(t, certs.ValidateWindowsTLSCertificate(replacement))
	require.NoError(t, b.vault.Close())

	active, _ := openMailBridge(t, dir, path).GetBridgeTLSCert()
	require.Equal(t, replacement, active)
}

func TestWindowsMailCustomCertificate(t *testing.T) {
	dir, path := t.TempDir(), filepath.Join(t.TempDir(), "tls.dat")
	b := openMailBridge(t, dir, path)
	custom := b.vault.GetCerts().Bridge
	certPath, keyPath := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")

	require.NoError(t, os.WriteFile(certPath, custom.Cert, 0o600))
	require.Error(t, b.SetBridgeTLSCertPath(certPath, keyPath))
	require.False(t, b.HasCustomTLSCertificate())

	require.NoError(t, os.WriteFile(keyPath, custom.Key, 0o600))
	require.NoError(t, b.SetBridgeTLSCertPath(certPath, keyPath))
	require.False(t, b.HasCustomTLSCertificate())
	require.NoError(t, b.vault.Close())

	require.NoError(t, os.Remove(path))
	b = openMailBridge(t, dir, path)
	require.True(t, b.HasCustomTLSCertificate())

	active, key := b.GetBridgeTLSCert()
	require.Equal(t, custom.Cert, active)
	require.Nil(t, key)
	require.NoFileExists(t, path)

	var installed []byte
	installer := func(cert []byte) error {
		installed = cert
		return nil
	}

	require.Error(t, b.installTLSCertificate(installer))
	require.Nil(t, installed)
	require.NoError(t, b.vault.Close())

	require.NoError(t, os.Remove(keyPath))
	b = openMailBridge(t, dir, path)
	require.False(t, b.HasCustomTLSCertificate())

	active, _ = b.GetBridgeTLSCert()
	require.NoError(t, certs.ValidateWindowsTLSCertificate(active))

	require.NoError(t, b.installTLSCertificate(installer))
	require.Equal(t, active, installed)
	require.NoError(t, b.vault.Close())
}

func TestWindowsMailCorruptIdentity(t *testing.T) {
	for _, invalidProfile := range []bool{true, false} {
		dir, path := t.TempDir(), filepath.Join(t.TempDir(), "tls.dat")
		b := openMailBridge(t, dir, path)
		legacy := b.vault.GetCerts().Bridge
		original, _ := b.GetBridgeTLSCert()
		require.NoError(t, b.vault.Close())

		if invalidProfile {
			require.NoError(t, saveMailIdentity(path, legacy))
		} else {
			require.NoError(t, writeProtectedFile(path, []byte("damaged")))
		}

		b = openMailBridge(t, dir, path)
		active, _ := b.GetBridgeTLSCert()
		require.NoError(t, certs.ValidateWindowsTLSCertificate(active))
		require.NotEqual(t, legacy.Cert, active)
		require.NotEqual(t, original, active)
		require.NoError(t, b.vault.Close())

		reopened, _ := openMailBridge(t, dir, path).GetBridgeTLSCert()
		require.Equal(t, active, reopened)
	}
}

func TestWindowsMailReadFailure(t *testing.T) {
	dir := t.TempDir()
	b := openMailBridge(t, dir, filepath.Join(dir, "tls.dat"))

	blocked := t.TempDir()
	b.locator = mailLocator{path: blocked}

	err := b.initTLS()
	require.ErrorContains(t, err, "read Windows mail TLS identity")
	require.NotContains(t, err.Error(), blocked)
	require.DirExists(t, blocked)
}

func TestWindowsCertificateMigrationReminder(t *testing.T) {
	b := openMailBridge(t, t.TempDir(), filepath.Join(t.TempDir(), "tls.dat"))
	b.unleashService = &unleash.Service{}
	b.lastVersion = semver.MustParse("3.27.2")
	b.curVersion = semver.MustParse("3.27.3")

	require.NoError(t, b.vault.RecordStartup(b.curVersion, true))

	showBanner, showNotification := b.WindowsCertificateMigration()
	require.True(t, showBanner)
	require.True(t, showNotification)

	b.lastVersion = b.curVersion
	showBanner, showNotification = b.WindowsCertificateMigration()
	require.True(t, showBanner)
	require.False(t, showNotification)

	require.NoError(t, b.DismissWindowsCertificateMigration())

	showBanner, showNotification = b.WindowsCertificateMigration()
	require.False(t, showBanner)
	require.False(t, showNotification)
	require.NoError(t, b.vault.Close())
}
