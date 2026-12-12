package grpccodec

import (
	"strings"
	"testing"

	"google.golang.org/grpc/encoding"
	"google.golang.org/grpc/encoding/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	servergrpc "github.com/ingvarmattis/example/gen/servergrpc/example"
)

func TestRegistered(t *testing.T) {
	if _, ok := encoding.GetCodecV2(proto.Name).(codec); !ok {
		t.Fatal("vtproto codec is not the registered proto codec")
	}
}

func TestRoundTrip(t *testing.T) {
	c := encoding.GetCodecV2(proto.Name)

	for _, name := range []string{"billing", strings.Repeat("x", 100<<10)} {
		data, err := c.Marshal(&servergrpc.StatusRequest{ServiceName: name})
		if err != nil {
			t.Fatal(err)
		}

		var got servergrpc.StatusRequest
		if err = c.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		data.Free()

		if got.GetServiceName() != name {
			t.Fatalf("round trip mismatch: %d bytes", len(got.GetServiceName()))
		}
	}
}

func TestFallback(t *testing.T) {
	c := encoding.GetCodecV2(proto.Name)

	data, err := c.Marshal(&emptypb.Empty{})
	if err != nil {
		t.Fatal(err)
	}

	if err = c.Unmarshal(data, &emptypb.Empty{}); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkMarshal(b *testing.B) {
	benchMarshal(b, encoding.GetCodecV2(proto.Name))
}

func BenchmarkMarshalDefault(b *testing.B) {
	benchMarshal(b, encoding.GetCodecV2(proto.Name).(codec).fallback)
}

func BenchmarkUnmarshal(b *testing.B) {
	benchUnmarshal(b, encoding.GetCodecV2(proto.Name))
}

func BenchmarkUnmarshalDefault(b *testing.B) {
	benchUnmarshal(b, encoding.GetCodecV2(proto.Name).(codec).fallback)
}

func benchMarshal(b *testing.B, c encoding.CodecV2) {
	b.Helper()

	msg := &servergrpc.StatusRequest{ServiceName: "billing"}

	for b.Loop() {
		data, _ := c.Marshal(msg)
		data.Free()
	}
}

func benchUnmarshal(b *testing.B, c encoding.CodecV2) {
	b.Helper()

	data, _ := c.Marshal(&servergrpc.StatusRequest{ServiceName: "billing"})

	for b.Loop() {
		var m servergrpc.StatusRequest
		_ = c.Unmarshal(data, &m)
	}
}
