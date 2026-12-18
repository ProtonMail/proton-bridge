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
	"crypto/tls"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Masterminds/semver/v3"
	"github.com/ProtonMail/proton-bridge/v3/internal/certs"
	"github.com/ProtonMail/proton-bridge/v3/internal/platform"
	"github.com/ProtonMail/proton-bridge/v3/internal/unleash"
	"github.com/ProtonMail/proton-bridge/v3/internal/vault"
	"github.com/sirupsen/logrus"
)

func (bridge *Bridge) initTLS() error {
	settings := bridge.vault.GetCerts()
	pair, custom := customCertificate(settings)
	if !custom {
		var err error
		pair, err = bridge.defaultCertificate(settings.Bridge)
		if err != nil {
			return err
		}
	}

	cert, err := tls.X509KeyPair(pair.Cert, pair.Key)
	if err != nil {
		return err
	}

	bridge.tlsConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	bridge.usesCustomTLSCert = custom

	customWindowsCert := runtime.GOOS == platform.WINDOWS && custom
	if customWindowsCert || certs.NewInstaller().LogCertInstallStatus(pair.Cert) {
		bridge.finishWindowsCertificateMigration()
	}

	return nil
}

func customCertificate(settings vault.Certs) (vault.Cert, bool) {
	if settings.CustomCertPath != "" && settings.CustomKeyPath != "" {
		cert, key, err := readPEMCert(settings.CustomCertPath, settings.CustomKeyPath)
		if err == nil {
			return vault.Cert{Cert: cert, Key: key}, true
		}
		logrus.Warn("Could not load custom TLS certificate, using the default")
	}

	return vault.Cert{}, false
}

func readPEMCert(certPEMPath, keyPEMPath string) ([]byte, []byte, error) {
	certPEM, err := os.ReadFile(filepath.Clean(certPEMPath))
	if err != nil {
		return nil, nil, err
	}

	keyPEM, err := os.ReadFile(filepath.Clean(keyPEMPath))
	if err != nil {
		return nil, nil, err
	}

	if _, err := tls.X509KeyPair(certPEM, keyPEM); err != nil {
		return nil, nil, err
	}

	return certPEM, keyPEM, nil
}

func (bridge *Bridge) SetBridgeTLSCertPath(certPath, keyPath string) error {
	bridge.tlsInstallMu.Lock()
	defer bridge.tlsInstallMu.Unlock()

	if _, _, err := readPEMCert(certPath, keyPath); err != nil {
		return fmt.Errorf("invalid certificate: %w", err)
	}

	return bridge.vault.SetBridgeTLSCertPath(certPath, keyPath)
}

func (bridge *Bridge) IsTLSCertificateInstalled() (bool, error) {
	cert, _ := bridge.GetBridgeTLSCert()

	trusted, err := certs.NewInstaller().IsCertInstalled(cert)
	if err == nil && trusted {
		bridge.finishWindowsCertificateMigration()
	}

	return trusted, err
}

func (bridge *Bridge) HasCustomTLSCertificate() bool {
	return bridge.usesCustomTLSCert
}

func (bridge *Bridge) InstallTLSCertificate() error {
	bridge.tlsInstallMu.Lock()
	defer bridge.tlsInstallMu.Unlock()

	if err := bridge.installTLSCertificate(certs.NewInstaller().InstallCertificate); err != nil {
		return err
	}

	bridge.finishWindowsCertificateMigration()

	return nil
}

func isWindowsCertificateMigrationUpgrade(goos string, firstStart bool, previous, current *semver.Version) bool {
	if goos != platform.WINDOWS || firstStart || !previous.GreaterThan(semver.MustParse("0.0.0")) {
		return false
	}

	fixed := semver.MustParse("3.27.3")

	return previous.LessThan(fixed) && !current.LessThan(fixed)
}

func (bridge *Bridge) WindowsCertificateMigration() (showBanner, showNotification bool) {
	if runtime.GOOS != platform.WINDOWS || !bridge.vault.PendingWindowsCertificateMigration() || bridge.HasCustomTLSCertificate() {
		return false, false
	}

	trusted, err := bridge.IsTLSCertificateInstalled()
	if err != nil {
		logrus.WithError(err).Warn("Could not check Windows certificate trust")
		return false, false
	}

	if trusted || bridge.GetFeatureFlagValue(unleash.WindowsCertificateNotificationDisabled) {
		return false, false
	}

	showBanner = true
	showNotification = isWindowsCertificateMigrationUpgrade(runtime.GOOS, bridge.firstStart, bridge.lastVersion, bridge.curVersion)

	return showBanner, showNotification
}

func (bridge *Bridge) DismissWindowsCertificateMigration() error {
	return bridge.vault.ClearWindowsCertificateMigration()
}

func (bridge *Bridge) finishWindowsCertificateMigration() {
	if runtime.GOOS != platform.WINDOWS || !bridge.vault.PendingWindowsCertificateMigration() {
		return
	}

	if err := bridge.DismissWindowsCertificateMigration(); err != nil {
		logrus.WithError(err).Warn("Could not clear the Windows certificate reminder")
	}
}
