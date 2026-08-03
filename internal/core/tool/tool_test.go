package tool_test

import (
	"testing"

	"numen/internal/core/tool"
)

func TestResultStatusMapping(t *testing.T) {
	if tool.Success(nil).Status != tool.ResultSuccess {
		t.Fatal("success should map to SUCCESS")
	}
	if tool.Error(tool.KindInvalid, "X", "x").Status != tool.ResultError {
		t.Fatal("error should map to ERROR")
	}
	if tool.Denied("D", "d").Status != tool.ResultDenied {
		t.Fatal("denied should map to DENIED")
	}
	if tool.Denied("D", "d").ErrorKind != tool.KindDenied {
		t.Fatal("denied should keep error kind")
	}
}
