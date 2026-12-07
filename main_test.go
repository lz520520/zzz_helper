package main

import "testing"

func TestListenAddress(t *testing.T) {
	if defaultListen != "127.0.0.1:34119" {
		t.Fatal("unexpected default", defaultListen)
	}
	for input, want := range map[string]string{
		defaultListen: defaultListen, "localhost:34119": defaultListen, "[::1]:3000": "[::1]:3000",
		"192.168.1.10:34119": "192.168.1.10:34119", ":34119": "", "0.0.0.0:34119": "", "[::]:34119": "", "[::ffff:0.0.0.0]:34119": "",
	} {
		addr, err := listenAddress(input)
		if addr != want || (err != nil) != (want == "") {
			t.Errorf("listenAddress(%q) = %q, %v", input, addr, err)
		}
	}
}
