package update

import "testing"

func TestParseVersionAcceptsOnlySemver(t *testing.T) {
	for _, good := range []string{"0.2.1", "10.0.0", "1.0.0-rc.1", "1.0.0-0A.is.legal", "1.0.0-x-y.2"} {
		if _, err := parseVersion(good); err != nil {
			t.Errorf("%q rejected: %v", good, err)
		}
	}
	for _, bad := range []string{"", "1.2", "1.2.3.4", "v1.2.3", "01.2.3", "1.02.3", "1.2.3+build", "1.2.x", "1.2.3-", "1.2.3-01", "1.2.3-a..b", "1.2.3-a_b"} {
		if _, err := parseVersion(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestVersionOrder(t *testing.T) {
	// The order from the semver specification, from oldest to newest.
	ordered := []string{
		"0.2.1", "0.2.2", "0.3.0", "0.10.0", "1.0.0-alpha", "1.0.0-alpha.1",
		"1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11",
		"1.0.0-rc.1", "1.0.0",
	}
	for i, a := range ordered {
		for j, b := range ordered {
			va, err := parseVersion(a)
			if err != nil {
				t.Fatal(err)
			}
			vb, err := parseVersion(b)
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			switch {
			case i < j:
				want = -1
			case i > j:
				want = 1
			}
			if got := va.compare(vb); got != want {
				t.Errorf("compare(%s, %s) = %d, want %d", a, b, got, want)
			}
		}
	}
}
