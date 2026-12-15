package gateway

import (
	"context"
	"net/netip"
	"net/url"
)

// A page web_fetch or the chat page's read_url reads may be read by a
// search API a plugin gives, when it reads pages too (its read hook) and
// the user picked it in Settings › Web search's Read pages with
// (settings.PageReader; iwinux on Discord: a crawler such as Search1API's
// reads what magpie's own fetch can't). It is asked as a search is: with
// its keys in their order, or its provider's accounts when it signs in,
// a key it refuses resting for its searches too, and a row of the request
// log for each ask (kind web_fetch). The URL goes to the plugin, and from
// it to the vendor, only when it names a public address, judged as
// magpie's own fetch judges it (publicPage): one at this computer or its
// network is never handed on. When the reader fails, or reads no text,
// magpie's own fetch reads the page. No model turn ever reads one.

// runPluginRead and runPluginReadAs ask a plugin's read hook in the host
// (a test's has no host).
// publicPage is whether u names a public address: an address that is
// one, or a name every address of which is (a fake-IP resolver's answer
// counts, as for publicTransport). fetchPrivate is left out: a host the
// user lets magpie's own fetch reach is still theirs, and not handed to a
// vendor. A name that doesn't resolve is not known to be public.
func publicPage(ctx context.Context, u *url.URL) bool {
	host := u.Hostname()
	if host == "" {
		return false
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return publicAddr(a.Unmap())
	}
	addrs, err := lookupIP(ctx, host)
	if err != nil {
		return false
	}
	addrs = dropLoon(addrs)
	if len(addrs) == 0 {
		return false
	}
	return fakeAnswer(addrs) || allAllowed(fetchAllow{}, addrs)
}

const kindWebFetch = "web_fetch"
