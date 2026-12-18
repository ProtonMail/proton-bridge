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
	"bytes"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ProtonMail/proton-bridge/v3/internal/certs"
	"github.com/ProtonMail/proton-bridge/v3/internal/vault"
	"github.com/sirupsen/logrus"
)

func (bridge *Bridge) GetBridgeTLSCert() ([]byte, []byte) {
	chain := bridge.tlsConfig.Certificates[0].Certificate
	var certificate bytes.Buffer
	for _, der := range chain {
		certificate.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	}

	return certificate.Bytes(), nil
}

var errCorruptIdentity = errors.New("corrupt Windows mail TLS identity")

func (bridge *Bridge) defaultCertificate(_ vault.Cert) (vault.Cert, error) {
	path := bridge.locator.GetMailTLSPath()
	pair, err := loadMailIdentity(path)
	if err == nil {
		return pair, nil
	}

	var pathErr *os.PathError
	switch {
	case errors.As(err, &pathErr) && errors.Is(pathErr.Err, os.ErrNotExist):
		logrus.Info("Creating the Windows mail TLS certificate")
	case errors.Is(err, errCorruptIdentity):
		logrus.Warn("Replacing the damaged Windows mail TLS certificate")
	case errors.As(err, &pathErr):
		return vault.Cert{}, fmt.Errorf("read Windows mail TLS identity: %w", pathErr.Err)
	default:
		return vault.Cert{}, err
	}

	pair, err = generateMailIdentity()
	if err != nil {
		return vault.Cert{}, err
	}

	if err := saveMailIdentity(path, pair); err != nil {
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return vault.Cert{}, fmt.Errorf("save Windows mail TLS identity: %w", err)
	}

	return pair, nil
}

func loadMailIdentity(path string) (vault.Cert, error) {
	data, err := readProtectedFile(path)
	if err != nil {
		return vault.Cert{}, err
	}

	defer clear(data)

	var pair vault.Cert
	if err := json.Unmarshal(data, &pair); err != nil {
		return vault.Cert{}, errCorruptIdentity
	}

	if _, err := tls.X509KeyPair(pair.Cert, pair.Key); err != nil {
		return vault.Cert{}, errCorruptIdentity
	}

	if err := certs.ValidateWindowsTLSCertificate(pair.Cert); err != nil {
		// A clock change can make an intact identity appear invalid.
		if errors.Is(err, certs.ErrTLSCertInvalidTime) {
			return vault.Cert{}, err
		}
		return vault.Cert{}, errCorruptIdentity
	}

	return pair, nil
}

func generateMailIdentity() (vault.Cert, error) {
	cert, key, err := certs.GenerateWindowsTLSCertificate()
	if err != nil {
		return vault.Cert{}, err
	}
	return vault.Cert{Cert: cert, Key: key}, nil
}

func saveMailIdentity(path string, pair vault.Cert) error {
	data, err := json.Marshal(pair)
	if err != nil {
		return err
	}

	defer clear(data)

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	return writeProtectedFile(path, data)
}

func (bridge *Bridge) installTLSCertificate(install func([]byte) error) error {
	if bridge.HasCustomTLSCertificate() {
		return errors.New("a Bridge-managed TLS certificate is required")
	}

	cert, _ := bridge.GetBridgeTLSCert()
	return install(cert)
}
