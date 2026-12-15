package darwin

import (
	"encoding/xml"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

// plistDict reads a plist file's top-level dict: each key and its value,
// a bool as "true"/"false" and anything else as its text.
func plistDict(t *testing.T, name string) map[string]string {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d := xml.NewDecoder(f)
	d.Strict = false
	out := map[string]string{}
	depth, key := 0, ""
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			depth++
			// plist > dict > key or value
			if depth != 3 {
				continue
			}
			switch e.Name.Local {
			case "true", "false":
				out[key] = e.Name.Local
				continue
			}
			var s string
			if err := d.DecodeElement(&s, &e); err != nil && e.Name.Local == "key" {
				t.Fatalf("%s: %v", name, err)
			}
			depth--
			if e.Name.Local == "key" {
				key = s
			} else {
				out[key] = s
			}
		case xml.EndElement:
			depth--
		}
	}
}

// Lite can coexist with Magpie and does not ask to drive other apps.
func TestLiteBundle(t *testing.T) {
	info := plistDict(t, "Info.plist")
	if info["CFBundleIdentifier"] != "io.github.boris-w.magpie-lite" || info["CFBundleDisplayName"] != "Magpie Lite" {
		t.Fatalf("wrong Lite bundle identity: %v", info)
	}
	if _, ok := info["NSAppleEventsUsageDescription"]; ok {
		t.Error("the gateway should not request Apple events")
	}
}

// macOS asks to let magpie find devices on the local network when it, or
// a program it starts, first reaches one: a Remote magpie, a model served
// on the network. The ask says why only with an
// NSLocalNetworkUsageDescription (Apple's TN3179), which magpie didn't
// have (dannisun0412, #8280).
func TestAppSaysWhyItUsesTheLocalNetwork(t *testing.T) {
	info := plistDict(t, "Info.plist")
	if info["CFBundleIdentifier"] != "io.github.boris-w.magpie-lite" {
		t.Fatalf("Info.plist read wrong: CFBundleIdentifier = %q (%v)", info["CFBundleIdentifier"], info)
	}
	if strings.TrimSpace(info["NSLocalNetworkUsageDescription"]) == "" {
		t.Errorf("Info.plist has no NSLocalNetworkUsageDescription (%v)", info)
	}
}

func TestLiteHasNoAutomationEntitlement(t *testing.T) {
	if ent := plistDict(t, "magpie.entitlements"); len(ent) != 0 {
		t.Errorf("unexpected entitlements: %v", ent)
	}
}
