package fake

import fakemodel "numen/internal/adapter/model/fake"

// NewFakeModel returns the shared deterministic model client used by eval tests.
func NewFakeModel() *fakemodel.Client {
	return fakemodel.New()
}
