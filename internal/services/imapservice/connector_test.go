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

package imapservice

import (
	"bytes"
	"context"
	"testing"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/go-proton-api"
	"github.com/ProtonMail/gopenpgp/v2/crypto"
	"github.com/ProtonMail/proton-bridge/v3/internal/services/imapservice/mocks"
	"github.com/ProtonMail/proton-bridge/v3/internal/usertypes"
	"github.com/ProtonMail/proton-bridge/v3/pkg/message/parser"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestFixGODT3003Labels(t *testing.T) {
	mockCtrl := gomock.NewController(t)

	log := logrus.WithField("test", "test")

	sharedLabels := newRWLabels()
	wr := sharedLabels.Write()
	wr.SetLabel("foo", proton.Label{
		ID:       "foo",
		ParentID: "bar",
		Name:     "Foo",
		Path:     []string{"bar", "Foo"},
		Color:    "",
		Type:     proton.LabelTypeFolder,
	}, "")

	wr.SetLabel("0", proton.Label{
		ID:       "0",
		ParentID: "",
		Name:     "Inbox",
		Path:     []string{"Inbox"},
		Color:    "",
		Type:     proton.LabelTypeSystem,
	}, "")

	wr.SetLabel("bar", proton.Label{
		ID:       "bar",
		ParentID: "",
		Name:     "boo",
		Path:     []string{"bar"},
		Color:    "",
		Type:     proton.LabelTypeFolder,
	}, "")

	wr.SetLabel("my_label", proton.Label{
		ID:       "my_label",
		ParentID: "",
		Name:     "MyLabel",
		Path:     []string{"MyLabel"},
		Color:    "",
		Type:     proton.LabelTypeLabel,
	}, "")

	wr.SetLabel("my_label2", proton.Label{
		ID:       "my_label2",
		ParentID: "",
		Name:     "MyLabel2",
		Path:     []string{labelPrefix, "MyLabel2"},
		Color:    "",
		Type:     proton.LabelTypeLabel,
	}, "")
	wr.Close()

	mboxs := []imap.MailboxNoAttrib{
		{
			ID:   "0",
			Name: []string{"Inbox"},
		},
		{
			ID:   "bar",
			Name: []string{"bar"},
		},
		{
			ID:   "foo",
			Name: []string{"bar", "Foo"},
		},
		{
			ID:   "my_label",
			Name: []string{"MyLabel"},
		},
		{
			ID:   "my_label2",
			Name: []string{labelPrefix, "MyLabel2"},
		},
	}

	rd := sharedLabels.Read()
	defer rd.Close()

	imapState := mocks.NewMockIMAPStateWrite(mockCtrl)

	imapState.EXPECT().PatchMailboxHierarchyWithoutTransforms(gomock.Any(), gomock.Eq(imap.MailboxID("bar")), gomock.Eq([]string{folderPrefix, "bar"}))
	imapState.EXPECT().PatchMailboxHierarchyWithoutTransforms(gomock.Any(), gomock.Eq(imap.MailboxID("foo")), gomock.Eq([]string{folderPrefix, "bar", "Foo"}))
	imapState.EXPECT().PatchMailboxHierarchyWithoutTransforms(gomock.Any(), gomock.Eq(imap.MailboxID("my_label")), gomock.Eq([]string{labelPrefix, "MyLabel"}))

	applied, err := fixGODT3003Labels(context.Background(), log, mboxs, rd, imapState)
	require.NoError(t, err)
	require.True(t, applied)
}

func TestFixGODT3003Labels_Noop(t *testing.T) {
	mockCtrl := gomock.NewController(t)

	log := logrus.WithField("test", "test")

	sharedLabels := newRWLabels()
	wr := sharedLabels.Write()
	wr.SetLabel("foo", proton.Label{
		ID:       "foo",
		ParentID: "bar",
		Name:     "Foo",
		Path:     []string{folderPrefix, "bar", "Foo"},
		Color:    "",
		Type:     proton.LabelTypeFolder,
	}, "")

	wr.SetLabel("0", proton.Label{
		ID:       "0",
		ParentID: "",
		Name:     "Inbox",
		Path:     []string{"Inbox"},
		Color:    "",
		Type:     proton.LabelTypeSystem,
	}, "")

	wr.SetLabel("bar", proton.Label{
		ID:       "bar",
		ParentID: "",
		Name:     "bar",
		Path:     []string{folderPrefix, "bar"},
		Color:    "",
		Type:     proton.LabelTypeFolder,
	}, "")

	wr.SetLabel("my_label", proton.Label{
		ID:       "my_label",
		ParentID: "",
		Name:     "MyLabel",
		Path:     []string{labelPrefix, "MyLabel"},
		Color:    "",
		Type:     proton.LabelTypeLabel,
	}, "")

	wr.SetLabel("my_label2", proton.Label{
		ID:       "my_label2",
		ParentID: "",
		Name:     "MyLabel2",
		Path:     []string{labelPrefix, "MyLabel2"},
		Color:    "",
		Type:     proton.LabelTypeLabel,
	}, "")
	wr.Close()

	mboxs := []imap.MailboxNoAttrib{
		{
			ID:   "0",
			Name: []string{"Inbox"},
		},
		{
			ID:   "bar",
			Name: []string{folderPrefix, "bar"},
		},
		{
			ID:   "foo",
			Name: []string{folderPrefix, "bar", "Foo"},
		},
		{
			ID:   "my_label",
			Name: []string{labelPrefix, "MyLabel"},
		},
		{
			ID:   "my_label2",
			Name: []string{labelPrefix, "MyLabel2"},
		},
	}

	rd := sharedLabels.Read()
	defer rd.Close()

	imapState := mocks.NewMockIMAPStateWrite(mockCtrl)
	applied, err := fixGODT3003Labels(context.Background(), log, mboxs, rd, imapState)
	require.NoError(t, err)
	require.False(t, applied)
}

func TestStripPlusAlias(t *testing.T) {
	cases := map[string]string{
		"one@three.com":     "one@three.com",
		"one+two@three.com": "one@three.com",
		"one@three+two.com": "one@three+two.com",
		"+one@three.com":    "+one@three.com",
		"@three.com":        "@three.com",
	}

	for given, want := range cases {
		require.Equal(t, want, stripPlusAlias(given), "input was %q", given)
	}
}

func TestEqualAddresse(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"one@three.com", "one@three.com", true},
		{"one@three.com", "one+two@three.com", true},
		{"OnE@thReE.com", "One@THree.com", true},
		{"one@three.com", "two@three.com", false},
		{"one+two@three.com", "two@three.com", false},
		{"one@three.com", "one@three+two.com", false},
	}

	for _, c := range cases {
		require.Equal(t, c.want, equalAddresses(c.a, c.b), "input was %q and %q", c.a, c.b)
	}
}

type fakeDraftAPIClient struct {
	APIClient
	metadataFn    func(ctx context.Context, filter proton.MessageFilter) ([]proton.MessageMetadata, error)
	createdReqs   []proton.CreateDraftReq
	filterQueries []proton.MessageFilter
}

func (f *fakeDraftAPIClient) GetMessageMetadataPage(ctx context.Context, _, _ int, filter proton.MessageFilter) ([]proton.MessageMetadata, error) {
	f.filterQueries = append(f.filterQueries, filter)
	if f.metadataFn != nil {
		return f.metadataFn(ctx, filter)
	}
	return nil, nil
}

func (f *fakeDraftAPIClient) CreateDraft(_ context.Context, _ *crypto.KeyRing, req proton.CreateDraftReq) (proton.Message, error) {
	f.createdReqs = append(f.createdReqs, req)
	return proton.Message{
		MessageMetadata: proton.MessageMetadata{ID: "new-draft-id"},
	}, nil
}

func TestCreateDraftWithParser_ResolvesParentIDAndAction(t *testing.T) {
	sender := proton.Address{
		ID:          "addr-1",
		DisplayName: "Me",
		Email:       "me@proton.me",
	}

	t.Run("reply with external In-Reply-To and References", func(t *testing.T) {
		api := &fakeDraftAPIClient{
			metadataFn: func(_ context.Context, filter proton.MessageFilter) ([]proton.MessageMetadata, error) {
				if filter.ExternalID == "parent-msg@example.com" {
					return []proton.MessageMetadata{{
						ID:    "proton-parent-1",
						Flags: proton.MessageFlagReceived,
					}}, nil
				}
				return nil, nil
			},
		}
		c := &Connector{
			addrID:      "addr-1",
			addressMode: usertypes.AddressModeCombined,
			client:      api,
			log:         logrus.WithField("test", "test"),
		}

		raw := "From: me@proton.me\r\n" +
			"To: alice@example.com\r\n" +
			"Subject: Re: Hello\r\n" +
			"Message-ID: <draft-1@proton.me>\r\n" +
			"In-Reply-To: <parent-msg@example.com>\r\n" +
			"References: <root@example.com> <parent-msg@example.com>\r\n" +
			"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
			"Reply body"

		p, err := parser.New(bytes.NewReader([]byte(raw)))
		require.NoError(t, err)

		_, err = c.createDraftWithParser(context.Background(), p, nil, sender)
		require.NoError(t, err)
		require.Len(t, api.createdReqs, 1)
		require.Equal(t, "proton-parent-1", api.createdReqs[0].ParentID)
		require.Equal(t, proton.ReplyAction, api.createdReqs[0].Action)
	})

	t.Run("reply with proton internal ID in split mode", func(t *testing.T) {
		api := &fakeDraftAPIClient{
			metadataFn: func(_ context.Context, filter proton.MessageFilter) ([]proton.MessageMetadata, error) {
				if len(filter.ID) == 1 && filter.ID[0] == "internal-parent-42" {
					require.Equal(t, "addr-1", filter.AddressID)
					return []proton.MessageMetadata{{
						ID:    "internal-parent-42",
						Flags: proton.MessageFlagReceived,
					}}, nil
				}
				return nil, nil
			},
		}
		c := &Connector{
			addrID:      "addr-1",
			addressMode: usertypes.AddressModeSplit,
			client:      api,
			log:         logrus.WithField("test", "test"),
		}

		raw := "From: me@proton.me\r\n" +
			"To: alice@example.com\r\n" +
			"Subject: Re: Internal\r\n" +
			"In-Reply-To: <internal-parent-42@protonmail.internalid>\r\n" +
			"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
			"Reply body"

		p, err := parser.New(bytes.NewReader([]byte(raw)))
		require.NoError(t, err)

		_, err = c.createDraftWithParser(context.Background(), p, nil, sender)
		require.NoError(t, err)
		require.Len(t, api.createdReqs, 1)
		require.Equal(t, "internal-parent-42", api.createdReqs[0].ParentID)
		require.Equal(t, proton.ReplyAction, api.createdReqs[0].Action)
	})

	t.Run("ignores draft message as parent", func(t *testing.T) {
		api := &fakeDraftAPIClient{
			metadataFn: func(_ context.Context, filter proton.MessageFilter) ([]proton.MessageMetadata, error) {
				return []proton.MessageMetadata{{
					ID:    "other-draft-id",
					Flags: 0, // neither Sent nor Received -> draft
				}}, nil
			},
		}
		c := &Connector{
			addrID:      "addr-1",
			addressMode: usertypes.AddressModeCombined,
			client:      api,
			log:         logrus.WithField("test", "test"),
		}

		raw := "From: me@proton.me\r\n" +
			"To: alice@example.com\r\n" +
			"Subject: Re: Draft\r\n" +
			"In-Reply-To: <other-draft@proton.me>\r\n" +
			"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
			"Body"

		p, err := parser.New(bytes.NewReader([]byte(raw)))
		require.NoError(t, err)

		_, err = c.createDraftWithParser(context.Background(), p, nil, sender)
		require.NoError(t, err)
		require.Len(t, api.createdReqs, 1)
		require.Empty(t, api.createdReqs[0].ParentID)
	})

	t.Run("forward sets ForwardAction", func(t *testing.T) {
		api := &fakeDraftAPIClient{
			metadataFn: func(_ context.Context, filter proton.MessageFilter) ([]proton.MessageMetadata, error) {
				if filter.ExternalID == "fwd-msg@example.com" {
					return []proton.MessageMetadata{{
						ID:    "proton-fwd-1",
						Flags: proton.MessageFlagReceived,
					}}, nil
				}
				return nil, nil
			},
		}
		c := &Connector{
			addrID:      "addr-1",
			addressMode: usertypes.AddressModeCombined,
			client:      api,
			log:         logrus.WithField("test", "test"),
		}

		raw := "From: me@proton.me\r\n" +
			"To: bob@example.com\r\n" +
			"Subject: Fwd: Hello\r\n" +
			"In-Reply-To: <fwd-msg@example.com>\r\n" +
			"X-Forwarded-Message-Id: <fwd-msg@example.com>\r\n" +
			"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
			"Forwarded body"

		p, err := parser.New(bytes.NewReader([]byte(raw)))
		require.NoError(t, err)

		_, err = c.createDraftWithParser(context.Background(), p, nil, sender)
		require.NoError(t, err)
		require.Len(t, api.createdReqs, 1)
		require.Equal(t, "proton-fwd-1", api.createdReqs[0].ParentID)
		require.Equal(t, proton.ForwardAction, api.createdReqs[0].Action)
	})

	t.Run("new draft without threading headers makes no metadata query", func(t *testing.T) {
		api := &fakeDraftAPIClient{}
		c := &Connector{
			addrID:      "addr-1",
			addressMode: usertypes.AddressModeCombined,
			client:      api,
			log:         logrus.WithField("test", "test"),
		}

		raw := "From: me@proton.me\r\n" +
			"To: alice@example.com\r\n" +
			"Subject: Brand New\r\n" +
			"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
			"Hello"

		p, err := parser.New(bytes.NewReader([]byte(raw)))
		require.NoError(t, err)

		_, err = c.createDraftWithParser(context.Background(), p, nil, sender)
		require.NoError(t, err)
		require.Empty(t, api.filterQueries)
		require.Len(t, api.createdReqs, 1)
		require.Empty(t, api.createdReqs[0].ParentID)
	})
}
