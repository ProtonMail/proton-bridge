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

package certs

import (
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	certChainCacheOnlyURLRetrieval = 0x00000004
	certChainDisableAuthRootUpdate = 0x00000100
	hresultCanceled                = syscall.Errno(0x800704c7)
)

func osSupportCertInstall() bool {
	return true
}

func uninstallCert([]byte) error {
	return errors.ErrUnsupported
}

func certificateInstallStatus(certPEM []byte) (present, trusted bool, err error) {
	cert, err := windowsCertificate(certPEM)
	if err != nil {
		return false, false, err
	}

	defer func() { _ = windows.CertFreeCertificateContext(cert) }()

	trustError, err := windowsSSLPolicy(cert, "127.0.0.1")

	return false, err == nil && trustError == 0, err
}

func installCert(certPEM []byte) error {
	if err := ValidateWindowsTLSCertificate(certPEM); err != nil {
		return err
	}

	cert, err := windowsCertificate(certPEM)
	if err != nil {
		return err
	}

	defer func() { _ = windows.CertFreeCertificateContext(cert) }()

	trustError, err := windowsSSLPolicy(cert, "127.0.0.1")
	if err != nil || trustError == 0 {
		return err
	}

	if trustError != uint32(windows.CERT_E_UNTRUSTEDROOT) {
		return sslPolicyError(trustError)
	}

	root := [...]uint16{'R', 'o', 'o', 't', 0}
	store, err := windows.CertOpenSystemStore(0, &root[0])
	if err != nil {
		return fmt.Errorf("open Windows user Root store: %w", err)
	}

	defer func() { _ = windows.CertCloseStore(store, 0) }()

	err = windows.CertAddCertificateContextToStore(store, cert, windows.CERT_STORE_ADD_NEW, nil)
	if errors.Is(err, windows.ERROR_CANCELLED) || errors.Is(err, hresultCanceled) {
		return ErrUserCanceledCertificateInstall
	}

	if err != nil && !errors.Is(err, syscall.Errno(windows.CRYPT_E_EXISTS)) {
		return fmt.Errorf("add certificate to Windows user Root store: %w", err)
	}

	trustError, err = windowsSSLPolicy(cert, "127.0.0.1")
	if err != nil {
		return err
	}

	if trustError != 0 {
		return sslPolicyError(trustError)
	}

	return nil
}

func windowsCertificate(certPEM []byte) (*windows.CertContext, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" || len(block.Bytes) == 0 {
		return nil, errors.New("invalid PEM certificate")
	}

	size := uint64(len(block.Bytes))
	if size > math.MaxUint32 {
		return nil, errors.New("certificate exceeds the Windows size limit")
	}

	cert, err := windows.CertCreateCertificateContext(windows.X509_ASN_ENCODING, &block.Bytes[0], uint32(size))
	if err != nil {
		return nil, fmt.Errorf("decode Windows certificate: %w", err)
	}

	return cert, nil
}

func windowsSSLPolicy(cert *windows.CertContext, host string) (uint32, error) {
	identifier := &windows.OID_PKIX_KP_SERVER_AUTH[0]

	chainParameters := windows.CertChainPara{
		Size: uint32(unsafe.Sizeof(windows.CertChainPara{})),
		RequestedUsage: windows.CertUsageMatch{
			Type:  windows.USAGE_MATCH_TYPE_AND,
			Usage: windows.CertEnhKeyUsage{Length: 1, UsageIdentifiers: &identifier},
		},
	}

	var chain *windows.CertChainContext
	if err := windows.CertGetCertificateChain(0, cert, nil, 0, &chainParameters,
		certChainCacheOnlyURLRetrieval|certChainDisableAuthRootUpdate, 0, &chain); err != nil {
		return 0, fmt.Errorf("build Windows certificate chain: %w", err)
	}

	defer windows.CertFreeCertificateChain(chain)

	name, err := windows.UTF16PtrFromString(host)
	if err != nil {
		return 0, err
	}

	sslPara := &windows.SSLExtraCertChainPolicyPara{
		AuthType:   windows.AUTHTYPE_SERVER,
		ServerName: name,
	}
	sslPara.Size = uint32(unsafe.Sizeof(*sslPara))

	policy := windows.CertChainPolicyPara{
		Size:            uint32(unsafe.Sizeof(windows.CertChainPolicyPara{})),
		ExtraPolicyPara: windows.Pointer(unsafe.Pointer(sslPara)), //nolint:gosec // Windows expects an opaque pointer to the SSL policy parameters.
	}

	status := windows.CertChainPolicyStatus{Size: uint32(unsafe.Sizeof(windows.CertChainPolicyStatus{}))}
	if err := windows.CertVerifyCertificateChainPolicy(windows.CERT_CHAIN_POLICY_SSL, chain, &policy, &status); err != nil {
		return 0, fmt.Errorf("evaluate Windows SSL certificate policy: %w", err)
	}

	return status.Error, nil
}

func sslPolicyError(code uint32) error {
	return fmt.Errorf("certificate rejected by Windows SSL policy (0x%08x): %w", code, syscall.Errno(code))
}
