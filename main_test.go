package main

import "testing"

func TestParsePort(t *testing.T) {
	tests := []struct {
		args []string
		want string // empty means an error is expected
	}{
		{nil, "8989"},
		{[]string{"2525"}, "2525"},
		{[]string{"65535"}, "65535"},
		{[]string{"65536"}, ""},
		{[]string{"0"}, ""},
		{[]string{""}, ""},
		{[]string{"-1"}, ""},
		{[]string{"http"}, ""},
		{[]string{"2525", "localhost"}, ""},
	}
	for _, test := range tests {
		got, err := parsePort(test.args)
		if got != test.want || (err != nil) != (test.want == "") {
			t.Errorf("parsePort(%q) = %q, %v; want %q", test.args, got, err, test.want)
		}
	}
}
