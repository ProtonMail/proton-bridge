// Copyright (c) 2026 Proton AG
// This file is part of Proton Mail Bridge.
// Proton Mail Bridge is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
// Proton Mail Bridge is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
// You should have received a copy of the GNU General Public License
// along with Proton Mail Bridge. If not, see <https://www.gnu.org/licenses/>.
import QtQml
import QtQuick
import QtQuick.Layouts
import QtQuick.Controls

Item {
    id: root

    property bool certificateLookupFailed: false
    readonly property bool onMacOS: (Backend.goos === "darwin")
    readonly property bool onWindows: (Backend.goos === "windows")
    property var wizard

    function selectClient(client) {
        wizard.client = client;
        const requiresTrust = onWindows ? !Backend.hasCustomTLSCertificate
            : onMacOS && (client === SetupWizard.Client.AppleMail || client === SetupWizard.Client.MicrosoftOutlook);
        const trusted = !requiresTrust || Backend.tlsCertificateTrust();
        certificateLookupFailed = trusted !== true && trusted !== false;
        if (trusted === true)
            wizard.continueClientSetup();
        else if (trusted === false)
            wizard.showCertInstall();
    }

    onVisibleChanged: {
        if (visible)
            certificateLookupFailed = false;
    }

    ColumnLayout {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        spacing: ProtonStyle.wizard_spacing_medium

        Label {
            Layout.alignment: Qt.AlignHCenter
            Layout.fillWidth: true
            Layout.topMargin: ProtonStyle.wizard_spacing_medium
            colorScheme: wizard.colorScheme
            horizontalAlignment: Qt.AlignHCenter
            text: qsTr("Select your email client")
            type: Label.LabelType.Title
            wrapMode: Text.WordWrap
        }
        ClientListItem {
            Layout.fillWidth: true
            colorScheme: wizard.colorScheme
            iconSource: "/qml/icons/ic-apple-mail.svg"
            text: "Apple Mail"
            visible: root.onMacOS

            onClicked: root.selectClient(SetupWizard.Client.AppleMail)
        }
        ClientListItem {
            Layout.fillWidth: true
            colorScheme: wizard.colorScheme
            iconSource: "/qml/icons/ic-microsoft-outlook.svg"
            text: "Microsoft Outlook"
            visible: root.onMacOS || root.onWindows

            onClicked: root.selectClient(SetupWizard.Client.MicrosoftOutlook)
        }
        ClientListItem {
            Layout.fillWidth: true
            colorScheme: wizard.colorScheme
            iconSource: "/qml/icons/ic-mozilla-thunderbird.svg"
            text: "Mozilla Thunderbird"

            onClicked: root.selectClient(SetupWizard.Client.MozillaThunderbird)
        }
        ClientListItem {
            Layout.fillWidth: true
            colorScheme: wizard.colorScheme
            iconSource: "/qml/icons/ic-other-mail-clients.svg"
            text: qsTr("Other")

            onClicked: root.selectClient(SetupWizard.Client.Generic)
        }
        Label {
            Layout.fillWidth: true
            color: colorScheme.signal_danger
            colorScheme: wizard.colorScheme
            horizontalAlignment: Text.AlignHCenter
            text: root.onWindows ? qsTr("Bridge couldn't check whether Windows trusts the certificate. Please try again.")
                                 : qsTr("Bridge could not check certificate trust. Try again.")
            type: Label.LabelType.Body
            visible: root.certificateLookupFailed
            wrapMode: Text.WordWrap
        }
        Button {
            Layout.fillWidth: true
            Layout.topMargin: 20
            colorScheme: wizard.colorScheme
            secondary: true
            secondaryIsOpaque: true
            text: qsTr("Setup later")

            onClicked: {
                root.wizard.closeWizard();
            }
        }
    }
}

