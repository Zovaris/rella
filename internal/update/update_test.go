package update

import "testing"

func TestAssetName(t *testing.T) {
	cases := []struct {
		goos, goarch, want string
	}{
		{"darwin", "arm64", "rella-macos-arm64"},
		{"darwin", "amd64", "rella-macos-x64"},
		{"linux", "amd64", "rella-linux-x64"},
		{"windows", "amd64", "rella-windows-x64.exe"},
	}
	for _, tc := range cases {
		got, err := assetName(tc.goos, tc.goarch)
		if err != nil || got != tc.want {
			t.Fatalf("%s/%s: got %q, %v; want %q", tc.goos, tc.goarch, got, err, tc.want)
		}
	}
	if _, err := assetName("plan9", "amd64"); err == nil {
		t.Fatal("unsupported OS should fail")
	}
}

func TestAvailable(t *testing.T) {
	if !available("v0.1.0", "dev") {
		t.Fatal("dev build should see an update")
	}
	if available("v0.1.0", "0.1.0") || available("v0.1.0", "v0.1.0") {
		t.Fatal("same version should not be available")
	}
	if !available("v0.2.0", "0.1.0") {
		t.Fatal("older version should see an update")
	}
}
