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

package grpc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ProtonMail/gluon/async"
	"github.com/ProtonMail/proton-bridge/v3/internal/certs"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func (s *Service) GetWindowsCertificateMigration(context.Context, *emptypb.Empty) (*WindowsCertificateMigration, error) {
	defer async.HandlePanic(s.panicHandler)

	showBanner, showNotification := s.bridge.WindowsCertificateMigration()
	response := &WindowsCertificateMigration{ShowBanner: showBanner}

	if showNotification {
		s.windowsCertificateReminder.Do(func() {
			response.ShowNotification = true
		})
	}

	return response, nil
}

func (s *Service) DismissWindowsCertificateMigration(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	defer async.HandlePanic(s.panicHandler)

	return &emptypb.Empty{}, s.bridge.DismissWindowsCertificateMigration()
}

func (s *Service) IsTLSCertificateInstalled(context.Context, *emptypb.Empty) (*wrapperspb.BoolValue, error) {
	defer async.HandlePanic(s.panicHandler)

	s.log.Info("IsTLSCertificateInstalled")

	installed, err := s.bridge.IsTLSCertificateInstalled()
	if err != nil {
		return nil, err
	}
	return wrapperspb.Bool(installed), nil
}

func (s *Service) InstallTLSCertificate(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	s.log.Info("InstallTLSCertificate")

	go func() {
		defer async.HandlePanic(s.panicHandler)
		err := s.bridge.InstallTLSCertificate()
		switch {
		case err == nil:
			_ = s.SendEvent(NewCertInstallSuccessEvent())
		case errors.Is(err, certs.ErrUserCanceledCertificateInstall):
			_ = s.SendEvent(NewCertInstallCanceledEvent())
		default:
			s.log.WithError(err).Error("Failed to install the Bridge TLS certificate")
			_ = s.SendEvent(NewCertInstallFailedEvent())
		}
	}()

	return &emptypb.Empty{}, nil
}

func (s *Service) ExportTLSCertificates(_ context.Context, folderPath *wrapperspb.StringValue) (*emptypb.Empty, error) {
	s.log.WithField("folderPath", folderPath).Info("ExportTLSCertificates")

	go func() {
		defer async.HandlePanic(s.panicHandler)

		cert, key := s.bridge.GetBridgeTLSCert()
		certFilename, keyFilename := certs.TLSExportFilenames(runtime.GOOS)

		if err := os.WriteFile(filepath.Join(folderPath.Value, certFilename), cert, 0o600); err != nil {
			_ = s.SendEvent(NewGenericErrorEvent(ErrorCode_TLS_CERT_EXPORT_ERROR))
			return
		}

		if keyFilename == "" {
			return
		}
		if err := os.WriteFile(filepath.Join(folderPath.Value, keyFilename), key, 0o600); err != nil {
			_ = s.SendEvent(NewGenericErrorEvent(ErrorCode_TLS_KEY_EXPORT_ERROR))
		}
	}()

	return &emptypb.Empty{}, nil
}
