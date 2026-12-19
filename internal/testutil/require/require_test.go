package require_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/gosolu/bloblang/internal/testutil/require"
)

type mockT struct {
	failed   bool
	failedNo int
	helpers  int
	msgs     []string
}

func (m *mockT) Errorf(format string, args ...any) {
	m.failed = true
	m.msgs = append(m.msgs, fmt.Sprintf(format, args...))
}

func (m *mockT) FailNow() {
	m.failedNo++
}

func (m *mockT) Helper() {
	m.helpers++
}

func TestRequireCallsFailNowOnFailure(t *testing.T) {
	passCase := func(name string, fn func(mt *mockT)) {
		t.Helper()
		mt := &mockT{}
		fn(mt)
		if mt.failed || mt.failedNo != 0 {
			t.Errorf("%s: expected pass, got failed=%v failNow=%d msgs=%v", name, mt.failed, mt.failedNo, mt.msgs)
		}
		if mt.helpers == 0 {
			t.Errorf("%s: expected Helper() to be called", name)
		}
	}
	failCase := func(name string, fn func(mt *mockT)) {
		t.Helper()
		mt := &mockT{}
		fn(mt)
		if !mt.failed || mt.failedNo != 1 {
			t.Errorf("%s: expected failure + FailNow, got failed=%v failNow=%d", name, mt.failed, mt.failedNo)
		}
		if mt.helpers == 0 {
			t.Errorf("%s: expected Helper() to be called", name)
		}
	}

	errBoom := errors.New("boom")
	passCase("Equal", func(mt *mockT) { require.Equal(mt, 1, 1) })
	failCase("Equal", func(mt *mockT) { require.Equal(mt, 1, 2) })
	passCase("NoError", func(mt *mockT) { require.NoError(mt, nil) })
	failCase("NoError", func(mt *mockT) { require.NoError(mt, errBoom) })
	passCase("Error", func(mt *mockT) { require.Error(mt, errBoom) })
	failCase("Error", func(mt *mockT) { require.Error(mt, nil) })
	passCase("True", func(mt *mockT) { require.True(mt, true) })
	failCase("True", func(mt *mockT) { require.True(mt, false) })
	passCase("Nil", func(mt *mockT) { require.Nil(mt, (*int)(nil)) })
	failCase("Nil", func(mt *mockT) { require.Nil(mt, 1) })
	passCase("NotNil", func(mt *mockT) { require.NotNil(mt, 1) })
	failCase("NotNil", func(mt *mockT) { require.NotNil(mt, (*int)(nil)) })
	passCase("IsType", func(mt *mockT) { require.IsType(mt, "", "a") })
	failCase("IsType", func(mt *mockT) { require.IsType(mt, "", 1) })
	passCase("Implements", func(mt *mockT) { require.Implements(mt, (*error)(nil), errBoom) })
	failCase("Implements", func(mt *mockT) { require.Implements(mt, (*error)(nil), 1) })
	passCase("Contains", func(mt *mockT) { require.Contains(mt, "abc", "b") })
	failCase("Contains", func(mt *mockT) { require.Contains(mt, "abc", "z") })
	passCase("Less", func(mt *mockT) { require.Less(mt, 1, 2) })
	failCase("Less", func(mt *mockT) { require.Less(mt, 2, 1) })
}
