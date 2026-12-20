package redis

import "testing"

func TestRejectAmbiguousNamespace(t *testing.T) {
	c := config()
	c.Namespace = "orders:a"
	if _, err := New(&fakeClient{}, c); err == nil {
		t.Fatal("accepted delimiter in namespace")
	}
}
