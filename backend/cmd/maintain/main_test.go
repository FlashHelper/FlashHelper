package main

import "testing"

func TestMaintenanceCLIIsBoundedAndTakesNoJWT(t *testing.T) {
	for _, args := range [][]string{{"-batch-size", "0"}, {"-batch-size", "1001"}, {"-timeout", "0s"}, {"-timeout", "-1s"}, {"-token", "secret"}, {"unexpected"}} {
		if _, _, err := options(args); err == nil {
			t.Fatal("invalid arguments", args)
		}
	}
	if n, timeout, err := options(nil); err != nil || n != 100 || timeout <= 0 {
		t.Fatal("maintenance defaults", err)
	}
}
