package runtime

import "testing"

func TestRequestValidation(t *testing.T) {
	if err := (Request{Version: ProtocolVersion, Event: "pre_tool"}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (Request{Version: 99, Event: "pre_tool"}).Validate(); err == nil {
		t.Fatal("expected version error")
	}
	if err := (Request{Version: ProtocolVersion}).Validate(); err == nil {
		t.Fatal("expected event error")
	}
}
