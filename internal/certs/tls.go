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
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"time"

	"github.com/ProtonMail/proton-bridge/v3/internal/platform"
	"github.com/pkg/errors"
)

// ErrTLSCertExpiresSoon is returned when the TLS certificate is about to expire.
var ErrTLSCertExpiresSoon = fmt.Errorf("TLS certificate will expire soon")

var ErrTLSCertInvalidTime = errors.New("mail certificate is not currently valid")

// TLSExportFilenames returns the certificate filename and the private key filename when key export is supported.
func TLSExportFilenames(goos string) (certFilename, keyFilename string) {
	if goos == platform.WINDOWS {
		return "cert.cer", ""
	}

	return "cert.pem", "key.pem"
}

// NewTLSTemplate creates a new TLS template certificate with a random serial number.
func NewTLSTemplate() (*x509.Certificate, error) {
	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, errors.Wrap(err, "failed to generate serial number")
	}

	return &x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Country:            []string{"CH"},
			Organization:       []string{"Proton AG"},
			OrganizationalUnit: []string{"Proton Mail"},
			CommonName:         "127.0.0.1",
		},
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(20 * 365 * 24 * time.Hour),
	}, nil
}

func GenerateWindowsTLSCertificate() (certPEM, keyPEM []byte, err error) {
	template, err := NewTLSTemplate()
	if err != nil {
		return nil, nil, err
	}

	// Windows shows the CN in the "install this certificate" prompt.
	template.Subject.CommonName = "Proton Mail Bridge"
	template.IsCA = false
	template.KeyUsage = x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	template.SignatureAlgorithm = x509.SHA256WithRSA

	now := time.Now().UTC()
	template.NotBefore = now.AddDate(0, 0, -7*7)
	template.NotAfter = now.AddDate(20, 0, 0)

	return GenerateCert(template)
}

// ValidateWindowsTLSCertificate checks the certificate before adding it to the
// user's Root store. DPAPI protects data per user, so another process running
// as the same user can replace tls.dat.
func ValidateWindowsTLSCertificate(certPEM []byte) error {
	certPEM = bytes.TrimSpace(certPEM)
	block, rest := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 ||
		!bytes.HasPrefix(certPEM, []byte("-----BEGIN CERTIFICATE-----")) || bytes.Count(certPEM, []byte("-----BEGIN ")) != 1 {
		return errors.New("expected one PEM mail certificate")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return errors.Wrap(err, "failed to parse mail certificate")
	}

	if !bytes.Equal(cert.RawIssuer, cert.RawSubject) {
		return errors.New("mail certificate must be self-issued")
	}

	if err := cert.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature); err != nil {
		return errors.Wrap(err, "invalid mail certificate self-signature")
	}

	now := time.Now()
	if now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
		return ErrTLSCertInvalidTime
	}

	return validateWindowsCertificateExtensions(cert)
}

func validateWindowsCertificateExtensions(cert *x509.Certificate) error {
	if len(cert.Extensions) != 4 {
		return errors.New("mail certificate must contain exactly the required extensions")
	}
	for _, extension := range cert.Extensions {
		switch extension.Id.String() {
		case "2.5.29.19":
			if !extension.Critical || !cert.BasicConstraintsValid || cert.IsCA || cert.MaxPathLen != -1 {
				return errors.New("mail certificate must have critical non-CA basic constraints")
			}
		case "2.5.29.15":
			if !extension.Critical || cert.KeyUsage != x509.KeyUsageDigitalSignature|x509.KeyUsageKeyEncipherment {
				return errors.New("mail certificate must have critical key usage for digital signature and key encipherment only")
			}
		case "2.5.29.37":
			if extension.Critical || len(cert.ExtKeyUsage) != 1 || cert.ExtKeyUsage[0] != x509.ExtKeyUsageServerAuth || len(cert.UnknownExtKeyUsage) != 0 {
				return errors.New("mail certificate must have extended key usage for server authentication only")
			}
		case "2.5.29.17":
			// crypto/x509 skips SAN types it doesn't recognize. Count every entry.
			var names []asn1.RawValue
			rest, err := asn1.Unmarshal(extension.Value, &names)
			if extension.Critical || err != nil || len(rest) != 0 || len(names) != 1 ||
				len(cert.IPAddresses) != 1 || len(cert.IPAddresses[0]) != net.IPv4len || !cert.IPAddresses[0].Equal(net.IPv4(127, 0, 0, 1)) {
				return errors.New("mail certificate must have 127.0.0.1 as its only subject alternative name")
			}
		default:
			return errors.Errorf("unexpected mail certificate extension %s", extension.Id)
		}
	}
	return nil
}

// GenerateCert generates a new TLS certificate and returns it as PEM.
var GenerateCert = func(template *x509.Certificate) ([]byte, []byte, error) { //nolint:gochecknoglobals
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, errors.Wrap(err, "failed to generate private key")
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, template, template, &priv.PublicKey, priv)
	if err != nil {
		return nil, nil, errors.Wrap(err, "failed to create certificate")
	}

	certPEM := new(bytes.Buffer)

	if err := pem.Encode(certPEM, &pem.Block{Type: "CERTIFICATE", Bytes: derBytes}); err != nil {
		return nil, nil, err
	}

	keyPEM := new(bytes.Buffer)

	if err := pem.Encode(keyPEM, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)}); err != nil {
		return nil, nil, err
	}

	return certPEM.Bytes(), keyPEM.Bytes(), nil
}

// GetConfig tries to load TLS config or generate new one which is then returned.
func GetConfig(certPEM, keyPEM []byte) (*tls.Config, error) {
	c, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, errors.Wrap(err, "failed to load keypair")
	}

	c.Leaf, err = x509.ParseCertificate(c.Certificate[0])
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse certificate")
	}

	if time.Now().Add(31 * 24 * time.Hour).After(c.Leaf.NotAfter) {
		return nil, ErrTLSCertExpiresSoon
	}

	caCertPool := x509.NewCertPool()
	caCertPool.AddCert(c.Leaf)

	//nolint:gosec  // We need to support older TLS versions for AppleMail and Outlook
	return &tls.Config{
		Certificates: []tls.Certificate{c},
		ServerName:   "127.0.0.1",
		ClientAuth:   tls.VerifyClientCertIfGiven,
		RootCAs:      caCertPool,
		ClientCAs:    caCertPool,
	}, nil
}
