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
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGetOldConfig(t *testing.T) {
	// Create new TLS template.
	tlsTemplate, err := NewTLSTemplate()
	require.NoError(t, err)

	// Make the template be an old key.
	tlsTemplate.NotBefore = time.Now().Add(-365 * 24 * time.Hour)
	tlsTemplate.NotAfter = time.Now()

	// Generate the certs from the template.
	certPEM, keyPEM, err := GenerateCert(tlsTemplate)
	require.NoError(t, err)

	// Generate the config from the certs -- it's going to expire soon so we don't want to use it.
	_, err = GetConfig(certPEM, keyPEM)
	require.Equal(t, err, ErrTLSCertExpiresSoon)
}

func TestGetValidConfig(t *testing.T) {
	// Create new TLS template.
	tlsTemplate, err := NewTLSTemplate()
	require.NoError(t, err)

	// Make the template be a new key.
	tlsTemplate.NotBefore = time.Now()
	tlsTemplate.NotAfter = time.Now().Add(2 * 365 * 24 * time.Hour)

	// Generate the certs from the template.
	certPEM, keyPEM, err := GenerateCert(tlsTemplate)
	require.NoError(t, err)

	// Generate the config from the certs -- it's not going to expire soon so we want to use it.
	config, err := GetConfig(certPEM, keyPEM)
	require.NoError(t, err)
	require.Equal(t, len(config.Certificates), 1)

	// Check the cert is valid.
	now, notValidAfter := time.Now(), config.Certificates[0].Leaf.NotAfter
	require.False(t, now.After(notValidAfter), "new certificate expected to be valid at %v but have valid until %v", now, notValidAfter)
}

func TestNewConfig(t *testing.T) {
	tlsTemplate, err := NewTLSTemplate()
	require.NoError(t, err)

	pemCert, pemKey, err := GenerateCert(tlsTemplate)
	require.NoError(t, err)

	cert, err := tls.X509KeyPair(pemCert, pemKey)
	require.NoError(t, err)
	require.NotNil(t, cert)
}

func TestWindowsCertificateProfile(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Second)
	certPEM, keyPEM, err := GenerateWindowsTLSCertificate()
	end := time.Now().UTC()

	require.NoError(t, err)
	require.NoError(t, ValidateWindowsTLSCertificate(certPEM))

	config, err := GetConfig(certPEM, keyPEM)
	require.NoError(t, err)

	cert := config.Certificates[0].Leaf
	publicKey, ok := cert.PublicKey.(*rsa.PublicKey)
	require.True(t, ok)
	require.Equal(t, 2048, publicKey.N.BitLen())
	require.Equal(t, x509.SHA256WithRSA, cert.SignatureAlgorithm)
	require.Equal(t, "Proton Mail Bridge", cert.Subject.CommonName)
	require.NoError(t, cert.VerifyHostname("127.0.0.1"))

	generatedAt := cert.NotBefore.AddDate(0, 0, 49)
	require.WithinRange(t, generatedAt, start, end)
	require.Equal(t, generatedAt.AddDate(20, 0, 0), cert.NotAfter)
}

func TestValidateWindowsTLSCertificateRejectsUnsafeCertificates(t *testing.T) {
	certPEM, keyPEM, err := GenerateWindowsTLSCertificate()
	require.NoError(t, err)

	config, err := GetConfig(certPEM, keyPEM)
	require.NoError(t, err)

	keyPair := config.Certificates[0]

	require.Error(t, ValidateWindowsTLSCertificate(append(append([]byte{}, certPEM...), keyPEM...)))

	tampered := append([]byte(nil), keyPair.Leaf.Raw...)
	tampered[len(tampered)-1] ^= 1
	require.ErrorContains(t, ValidateWindowsTLSCertificate(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: tampered})), "self-signature")

	for name, change := range map[string]func(*x509.Certificate){
		"CA": func(cert *x509.Certificate) { cert.IsCA = true },
		"certificate signing": func(cert *x509.Certificate) {
			cert.KeyUsage |= x509.KeyUsageCertSign
		},
		"missing basic constraints": func(cert *x509.Certificate) { cert.BasicConstraintsValid = false },
		"unexpected extension": func(cert *x509.Certificate) {
			cert.SubjectKeyId = []byte{1, 2, 3}
		},
		"noncritical basic constraints": func(cert *x509.Certificate) {
			cert.ExtraExtensions = []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 19}, Value: []byte{0x30, 0x00}}}
		},
		"non-CA with path length": func(cert *x509.Certificate) {
			cert.ExtraExtensions = []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 19}, Critical: true, Value: []byte{0x30, 3, 2, 1, 0}}}
		},
		"client authentication": func(cert *x509.Certificate) {
			cert.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}
		},
		"unknown extended key usage": func(cert *x509.Certificate) {
			cert.UnknownExtKeyUsage = []asn1.ObjectIdentifier{{1, 2, 3, 4}}
		},
		"different IP address": func(cert *x509.Certificate) { cert.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 2)} },
		"additional DNS name":  func(cert *x509.Certificate) { cert.DNSNames = []string{"localhost"} },
		"additional registered ID": func(cert *x509.Certificate) {
			cert.ExtraExtensions = []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 17},
				Value: []byte{0x30, 0x0a, 0x87, 0x04, 127, 0, 0, 1, 0x88, 0x02, 0x2a, 0x03}}}
		},
		"expired": func(cert *x509.Certificate) {
			cert.NotBefore = cert.NotBefore.AddDate(-1, 0, 0)
			cert.NotAfter = cert.NotBefore.AddDate(0, 0, 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			template := *keyPair.Leaf
			change(&template)

			der, err := x509.CreateCertificate(rand.Reader, &template, &template, template.PublicKey, keyPair.PrivateKey)
			require.NoError(t, err)

			require.Error(t, ValidateWindowsTLSCertificate(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
		})
	}
}
