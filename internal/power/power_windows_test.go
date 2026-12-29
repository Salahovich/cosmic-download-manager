package power

import "testing"

// Whether Windows then stays awake shows "powercfg /requests" to an administrator.
func TestKeepAwake(t *testing.T) {
	for _, on := range []bool{true, true, false, true, false} {
		KeepAwake(on)
		if awake.on != on {
			t.Fatalf("Windows did not accept %v", on)
		}
	}
}

// Asking for the right does nothing to the computer yet.
func TestMayShutDown(t *testing.T) {
	if err := mayShutDown(); err != nil {
		t.Error(err)
	}
}
