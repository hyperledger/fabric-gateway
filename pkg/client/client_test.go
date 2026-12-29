// Copyright IBM Corp. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/hyperledger/fabric-protos-go-apiv2/peer"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type rejectingDeliverServer struct {
	peer.UnimplementedDeliverServer
}

func (*rejectingDeliverServer) Deliver(peer.Deliver_DeliverServer) error {
	return status.Error(codes.PermissionDenied, "rejected")
}

func (*rejectingDeliverServer) DeliverFiltered(peer.Deliver_DeliverFilteredServer) error {
	return status.Error(codes.PermissionDenied, "rejected")
}

func (*rejectingDeliverServer) DeliverWithPrivateData(peer.Deliver_DeliverWithPrivateDataServer) error {
	return status.Error(codes.PermissionDenied, "rejected")
}

// lateSendStream keeps sending until the server has ended the stream, so that the caller reliably sees Send fail.
type lateSendStream struct {
	grpc.ClientStream
}

func (stream lateSendStream) SendMsg(message any) error {
	for {
		if err := stream.ClientStream.SendMsg(message); err != nil {
			return err
		}
		time.Sleep(time.Millisecond)
	}
}

func TestDeliverStreamFinishedWhenSendFails(t *testing.T) {
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	peer.RegisterDeliverServer(server, &rejectingDeliverServer{})
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(server.Stop)

	connection, err := grpc.NewClient(
		"passthrough:///bufconn",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpc.WithStreamInterceptor(func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string,
			streamer grpc.Streamer, opts ...grpc.CallOption,
		) (grpc.ClientStream, error) {
			stream, err := streamer(ctx, desc, cc, method, opts...)
			if err != nil {
				return nil, err
			}
			return lateSendStream{stream}, nil
		}),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })

	network := AssertNewTestGateway(t, WithClientConnection(connection)).GetNetwork("NETWORK")

	for name, events := range map[string]func(context.Context, grpc.CallOption) error{
		"block events": func(ctx context.Context, option grpc.CallOption) error {
			request, err := network.NewBlockEventsRequest()
			require.NoError(t, err)
			_, err = request.Events(ctx, option)
			return err
		},
		"filtered block events": func(ctx context.Context, option grpc.CallOption) error {
			request, err := network.NewFilteredBlockEventsRequest()
			require.NoError(t, err)
			_, err = request.Events(ctx, option)
			return err
		},
		"block and private data events": func(ctx context.Context, option grpc.CallOption) error {
			request, err := network.NewBlockAndPrivateDataEventsRequest()
			require.NoError(t, err)
			_, err = request.Events(ctx, option)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			finished := false
			err := events(ctx, grpc.OnFinish(func(error) { finished = true }))

			require.Equal(t, codes.PermissionDenied, status.Code(err), "status code")
			require.True(t, finished, "stream was not finished")
		})
	}
}
