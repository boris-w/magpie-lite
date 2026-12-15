// Package gui hosts the desktop app: a tray panel and a regular window that
// share one small web UI. The UI talks to Go over a tiny JSON API served by
// the same handler that serves the static assets, so no binding generator or
// bundler is involved.
package gui

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/applog"
	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/filememo"
	"github.com/yetone/magpie/internal/fonts"
	"github.com/yetone/magpie/internal/fx"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/imgmask"
	"github.com/yetone/magpie/internal/lastgood"
	"github.com/yetone/magpie/internal/lazyre"
	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/masking"
	"github.com/yetone/magpie/internal/mcpauth"
	"github.com/yetone/magpie/internal/netproxy"
	"github.com/yetone/magpie/internal/notices"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/redact"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/settingsapi"
	"github.com/yetone/magpie/internal/usage"
)

// cliBehindRoutes serves the advice's "Hide until the next version".
func cliBehindRoutes(mux *http.ServeMux) {
	// Settings › About's Open-source licenses: the notices this binary
	// carries (notices.Text, THIRD_PARTY_NOTICES)
	mux.HandleFunc("GET /api/notices", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, map[string]string{"text": notices.Text})
	})

	return

}

// a var so tests can ask again
// the dismiss handler writes cliBehindVal while state() reads it on other goroutines
// Version is the build's version string, shown in Settings.
var Version = "dev"

// Windows is what the API needs from the host application.
type Windows interface {
	HidePanel()
	// ShowMain brings the window up, on the named tab when view is set.
	ShowMain(view string)
	Quit()
	// OpenURL hands a link to the system browser. The error is the browser's
	// not starting, which a sign-in shows with its link (#2043).
	OpenURL(url string) error
	// OpenFolder shows a folder in the system file manager.
	OpenFolder(path string) error
	// ChooseFolder asks for a folder in the system's picker: "" when the
	// user cancels it.
	ChooseFolder(title string) (string, error)
	// Copy puts text on the system clipboard, which the page's own
	// navigator.clipboard can't always reach from inside the app.
	Copy(text string) bool
	// FitPanel asks for the panel to be tall enough for its content.
	FitPanel(height int, g Glide)
	// TintPanel paints the panel's tint behind the page, where the system
	// keeps up with the panel's size; false when it can't, for the page to
	// go on painting it itself.
	TintPanel(rgba [4]uint8, ms int) bool
	// TintTitleBar paints the window's title bar the page's colour, where
	// the system draws one (Windows); false where there is none to paint.
	TintTitleBar(rgba [4]uint8, dark bool) bool
	// SetTextSize zooms the window's and the panel's pages to percent
	// (settings.TextSizes), the panel's size with them.
	SetTextSize(percent int)
}

// clientJSON is an agent, or another client the gateway knows, as a
// request from it is drawn.
type clientJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
}

type stateJSON struct {
	Clients []clientJSON `json:"clients"` // who a request may come from, by id
	Catalog string       `json:"catalog"`
	Notice  string       `json:"notice,omitempty"` // advice after a change, e.g. "restart Codex"
	// CLIBehind is the terminal's magpie command, told to the user when
	// it's a copied file rather than the installer's link: a copy can't
	// follow updates (#531's lesson). "" when it's the link or absent, or
	// the advice was dismissed for this version.
	CLIBehind string `json:"cliBehind,omitempty"`
	// ConfigBlocked is the folder this user can't write that keeps magpie
	// from saving its files (a ~/.config sudo left root's), which the
	// window offers to make theirs again; "" when magpie can save
	ConfigBlocked string            `json:"configBlocked,omitempty"`
	Settings      settings.Settings `json:"settings"`
	// FX is the dollar-to-yuan rate the cny currency choice shows costs at,
	// here too (not only in settingsJSON) so a cost drawn before the reader
	// ever opens Settings already converts, if cny was chosen last time.
	FX fxJSON `json:"fx"`
	// Unlisted are the models kept for routing groups, which the pickers
	// don't offer: a filter that finds one of them says why it isn't there
	Unlisted []unlistedJSON `json:"unlisted,omitempty"`
	// Recovered are magpie's files a crash left unreadable (all zero,
	// #1505) that were read from their last good generation: the page
	// tells the user once each
	Recovered []lastgood.Note `json:"recovered,omitempty"`
	// Last: this is the state kept from the last read (laststate.go), for
	// the page to draw while the fresh one is read
	Last bool `json:"last,omitempty"`
	// Served is how many models magpie serves, groups left out: the Get
	// started card's first step ("add a model source") is done once
	// there is one, agents found or not
	Served int `json:"served"`
	// GatewayOther is a magpie of another version serving the gateway in
	// this one's place, which the Agents page says (gateway_older.go)
	GatewayOther *gatewaySkew `json:"gatewayOther,omitempty"`
	// GatewayHeld: the program that has the gateway's port when this magpie
	// couldn't listen on it, as far as it could be read (gateway.PortHeld)
	GatewayHeld *gateway.PortHeld `json:"gatewayHeld,omitempty"`
	// Gateway is where the gateway listens (gateway.URL()): the sidebar's
	// line, read once, reads it again when MAGPIE_ADDR or settings.json's
	// port moved it while the page was open (#8856)
	Gateway string `json:"gateway,omitempty"`
	// Fetching: a plugin's account offers the models from before its
	// sign-in or the plugins changed while they are listed again
	// (provider.PluginListsComing); the page reads again until they are
	// in, an open model picker with them (#8562)
	Fetching bool `json:"fetching,omitempty"`
}

// unlistedJSON is a model of a provider kept for routing groups, and the
// groups ("group/<id>") it is used through, none when it is in no group.
type unlistedJSON struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Provider string   `json:"provider"`
	Icon     string   `json:"icon,omitempty"`
	Groups   []string `json:"groups"`
}

// fxJSON is a USD→CNY rate as the UI shows it: the number a cost is
// multiplied by, when it was last learned (unset for Fallback, never
// learned from anywhere), and whether that's stale — the Settings page's
// currency row puts these in its tooltip.
type fxJSON struct {
	Rate  float64    `json:"rate"`
	At    *time.Time `json:"at,omitempty"`
	Stale bool       `json:"stale"`
	// Yuan, with the currency "provider", are the providers whose costs
	// are shown in yuan, as they sell in it (provider.PricesInYuan)
	Yuan []string `json:"yuan,omitempty"`
}

// costFX is currentFX with, for the currency "provider", which providers'
// costs are in yuan.
func costFX(s settings.Settings) fxJSON {
	out := currentFX()
	if s.Currency == settings.CurrencyByProvider {
		out.Yuan = provider.YuanPriced()
	}
	return out
}

// currentFX is the rate known now, never waited for: a stale one is asked
// for behind it and shown on the next look (#541: the state waited up to
// 4s on the network after each TTL, at every morning's start-up).
func currentFX() fxJSON {
	r := fx.Soon()
	out := fxJSON{Rate: r.CNYPerUSD, Stale: r.Stale()}
	if !r.At.IsZero() {
		at := r.At
		out.At = &at
	}
	return out
}

// settingsJSON is the Settings page: the two choices plus the facts it shows.
type settingsJSON struct {
	settings.Settings
	Version string `json:"version"`
	Dir     string `json:"dir"`     // where magpie keeps its files, as shown
	Gateway string `json:"gateway"` // the local endpoint
	// ImageReader is the reader masking reads the text in images with
	// on this computer (imgmask.Available); "" when there is none, so
	// Privacy says images go unread
	ImageReader string `json:"imageReader"`
	// PanelKeys is whether the quick panel's shortcut can be set here
	// (panelkey.go)
	PanelKeys panelKeysJSON `json:"panelKeys"`
	// PublicURL is MAGPIE_PUBLIC_URL while other machines are let in
	// (shared, or MAGPIE_ADDR on the network): where they reach the
	// gateway, shown beside the local address agents here are pointed at
	// (#1551)
	PublicURL string `json:"publicURL,omitempty"`
	// PublicKind is gateway.URLKind's of PublicURL: "local" (a private
	// network's address), "internet", or "" for a name; the page names
	// it by that, not as public whatever it is
	PublicKind string `json:"publicKind,omitempty"`
	// MAGPIE_ADDR, when it sets the gateway's address over Settings' port
	AddrEnv string `json:"addrEnv,omitempty"`
	// NameEnv is MAGPIE_NAME: what this magpie is called while Settings'
	// Name is empty (settings.InstanceName)
	NameEnv string `json:"nameEnv,omitempty"`
	// MAGPIE_ALLOW_IPS, when it sets the allow list over Settings', and
	// the list it sets; OnNetwork: MAGPIE_ADDR listens on the network, so
	// the list is shown even while sharing is off
	AllowIPsEnv     string   `json:"allowIPsEnv,omitempty"`
	AllowIPsFromEnv []string `json:"allowIPsFromEnv,omitempty"`
	OnNetwork       bool     `json:"onNetwork,omitempty"`
	// InContainer: magpie runs in a container, where MAGPIE_ADDR on the
	// network is how its port is published at all
	InContainer bool `json:"inContainer,omitempty"`
	// the client certificates issued and still good (mtls.go), while
	// other computers can reach magpie or mTLS is on; MTLSSaved: the
	// folder the one just issued was saved to
	MTLSCerts []mtlsCert `json:"mtlsCerts,omitempty"`
	MTLSErr   string     `json:"mtlsError,omitempty"`
	MTLSSaved string     `json:"mtlsSaved,omitempty"`
	// JoinOn: a password is set to join with (join.go); the password
	// itself is never sent
	JoinOn bool `json:"joinOn,omitempty"`
	// Dir is the data folder beside a portable magpie (#508)
	Portable bool `json:"portable,omitempty"`
	// Log is the log the desktop app writes (applog), as shown; "" for a
	// magpie writing none (magpie web)
	Log string `json:"log,omitempty"`
	// WSL is whether there is WSL to look in for agents (Windows), for
	// Settings' Detect agents in WSL (#1264)
	WSL bool `json:"wsl,omitempty"`
	// GPU is Linux's GPU rendering row (gpurender.go): magpie's pick,
	// this run's, and the WEBKIT_* variables the user set; nil elsewhere
	GPU *gpuJSON `json:"gpu,omitempty"`
	// Rekeyed is what an agent beyond loopback, given the sharing key,
	// couldn't be set again with when sharing changed (agent.Rekey), or
	// any agent when a key was asked of this computer's (library.SetKeyHere)
	Rekeyed string `json:"rekeyed,omitempty"`
	// Notice is a Settings row's warning when a setting can't take effect:
	// the Codex subagents row when Codex's own multi_agent_v2 is on in the
	// config magpie routes (#141)
	Notice string `json:"notice,omitempty"`
	// Mac apps that explicitly handle .command files, for resumed sessions.
	TerminalApps    []terminalChoice `json:"terminalApps,omitempty"`
	TerminalDefault string           `json:"terminalDefault,omitempty"`
	OTelEnv         bool             `json:"otelEnv,omitempty"`
	// NoAccountsEnv is MAGPIE_NO_ACCOUNTS set, which keeps account
	// discovery off for this run whatever Settings has (#1535)
	NoAccountsEnv bool `json:"noAccountsEnv,omitempty"`
	// RequestTextHidden: Show request content is off as the gateway reads
	// it (gateway.HidesRequestText): turned off, or in gateway mode and
	// not turned on, which the switch shows
	RequestTextHidden bool `json:"requestTextHidden,omitempty"`
	// GatewayPaused: the user paused the gateway (gatewaypause.go)
	GatewayPaused bool `json:"gatewayPaused,omitempty"`
	// ClaudeCodeKept: magpie's cache holds a Claude Code it downloaded,
	// which the Claude editor offers to delete while the download is off
	// (claudecode_download.go)
	ClaudeCodeKept bool `json:"claudeCodeKept,omitempty"`
	Web            bool `json:"web,omitempty"`
	// the proxy vendor requests go through now, and where it came from:
	// settings, environment, system, off or none
	// SavedProxies are the named proxies, without their passwords
	SavedProxies []savedProxyJSON `json:"proxies"`
	ProxyNow     string           `json:"proxyNow"`
	ProxySource  string           `json:"proxySource"`
	// whether magpie opens at login: the system's record, not a setting;
	// LoginAllow, the record is there but the user switched it off in
	// System Settings › Login Items, which is where it's allowed again
	Login      bool `json:"login"`
	LoginAllow bool `json:"loginAllow,omitempty"`
	// the model that describes images when Vision names none, and those
	// that can be named
	VisionAuto   string     `json:"visionAuto,omitempty"`
	VisionModels []modelRef `json:"visionModels"`
	// the Vision the user picked when magpie can't find it any more:
	// VisionAuto describes in its place, and the row says so
	VisionMissing string `json:"visionMissing,omitempty"`
	// VisionNotMarked are the custom providers (AddedByAddress) with a model left
	// out of VisionModels only because nothing says it takes images: the
	// user can say so in the provider's Model settings (nexnull on Discord)
	VisionNotMarked []string `json:"visionNotMarked,omitempty"`
	// the reasoning levels of the model that describes images now, and the
	// one it is asked at when one is picked (VisionEffort fitted to them)
	VisionEfforts   []string `json:"visionEfforts,omitempty"`
	VisionEffortNow string   `json:"visionEffortNow,omitempty"`
	// the models Codex's thread titles may be sent to (CodexTitles, #705)
	TitleModels []modelRef `json:"titleModels"`
	// the model the listings are translated with when Translate names
	// none (translateAuto), and the Translate picked that magpie can't
	// find any more; the row offers TitleModels, every model a side job
	// can go to
	TranslateAuto    string `json:"translateAuto,omitempty"`
	TranslateMissing string `json:"translateMissing,omitempty"`
	// the GroupDraft picked that magpie can't find any more: a group is
	// drafted with Automatic's model in its place (draftModel), and the
	// row says so
	GroupDraftMissing string `json:"groupDraftMissing,omitempty"`
	// the models a request masking would change may go to as written
	// (RedactRouteTo): those whose every route is set to go unmasked
	// (gateway.MaskRoute)
	MaskRouteModels []modelRef `json:"maskRouteModels"`
	// every masking setting as Settings › Privacy's Copy writes it
	// (masking.ExportText), and its fingerprint (masking.Fingerprint),
	// which two magpies that mask alike share; "" when nothing is masked
	MaskingSet   string `json:"maskingSet"`
	MaskingPrint string `json:"maskingPrint"`
	// the providers the user set to Send requests unmasked
	// (provider.SkipsRedaction), listed in Settings › Privacy, each a way
	// to its editor, so the switch is found from where masking is
	// (CrazyMouse_TT on X)
	UnmaskedProviders []modelRef `json:"unmaskedProviders"`
	// what each of the disabled models (#1867) turns off now, by pattern
	DisabledHits map[string][]string `json:"disabledHits,omitempty"`
	// the model magpie's generate_image tool draws with when ImageGen
	// names none, and those that can be named
	ImageGenAuto string `json:"imageGenAuto,omitempty"`
	// the ImageGen the user picked when magpie can't find it any more
	ImageGenMissing string `json:"imageGenMissing,omitempty"`
	// the listed model the ImageGen the user picked stands for, when it
	// isn't listed itself: a ChatGPT account's gpt-image-2.5, saved when
	// magpie listed it, is its one GPT Image (gateway.ListedDrawer, #1865)
	ImageGenShown  string     `json:"imageGenShown,omitempty"`
	ImageGenModels []modelRef `json:"imageGenModels"`
	// the ImageGen the user picked is one unticked in its provider's
	// editor since (provider.HiddenDrawers): it still draws, and is
	// listed, as picked, with the row saying it is hidden
	ImageGenHidden bool `json:"imageGenHidden,omitempty"`
	// the model a video request that names none is made with when
	// VideoGen names none (gateway.AutoVideomaker), the VideoGen picked
	// when magpie can't find it any more, and those that can be picked:
	// each provider's video models, a custom provider's the user marked
	// (#1399) among them, less those unticked in its editor
	VideoGenAuto    string     `json:"videoGenAuto,omitempty"`
	VideoGenMissing string     `json:"videoGenMissing,omitempty"`
	VideoGenModels  []modelRef `json:"videoGenModels"`
	// Settings › Models › Speech, as Images' (Hank on Discord): the model
	// speech is turned into text with when SpeechToText names none, and
	// text read aloud with when TextToSpeech does (gateway.FirstServing),
	// the pick when magpie can't find it any more, and those that can be
	// picked (gateway.ServingAll), with the routing groups that have such a
	// member
	SpeechToTextAuto    string     `json:"speechToTextAuto,omitempty"`
	SpeechToTextMissing string     `json:"speechToTextMissing,omitempty"`
	SpeechToTextModels  []modelRef `json:"speechToTextModels"`
	TextToSpeechAuto    string     `json:"textToSpeechAuto,omitempty"`
	TextToSpeechMissing string     `json:"textToSpeechMissing,omitempty"`
	TextToSpeechModels  []modelRef `json:"textToSpeechModels"`
	// the web search APIs a model's search goes to when no provider can
	// search (#419), their keys masked; the ones that can be added; and
	// the provider that searches first, if one does
	SearchAPIs     []searchAPIJSON    `json:"searchAPIs"`
	SearchVendors  []searchVendorJSON `json:"searchVendors"`
	SearchProvider string             `json:"searchProvider,omitempty"`
	// the providers Settings' Searcher may name, the one magpie picks when
	// it names none, why the one it names isn't used (gateway.Searcher*),
	// and the relays said to search that are never picked automatically (#359)
	SearchChoices []searchChoiceJSON `json:"searchChoices"`
	SearchAuto    string             `json:"searchAuto,omitempty"`
	SearchUnused  string             `json:"searchUnused,omitempty"`
	// the reasoning levels of the model that searches now, and the one it
	// is asked at when one is picked (SearcherEffort fitted to them)
	SearchEfforts   []string `json:"searchEfforts,omitempty"`
	SearchEffortNow string   `json:"searchEffortNow,omitempty"`
	SearchRelays    []string `json:"searchRelays,omitempty"`
	// the last search the one it names didn't make, since it last
	// searched: no other provider searched in its place (Gearclickist on
	// Discord)
	SearchFailed *searchFailedJSON `json:"searchFailed,omitempty"`
	// the providers on that aren't offered, as they can't search the web
	// by themselves (#825); not one whose sign-in a search API on the
	// list searches with (agy-cli's agy, Kayphoon on Discord)
	SearchLeftOut []string `json:"searchLeftOut,omitempty"`
	// the GitHub token the library asks GitHub with, masked, and where it
	// is from ("settings", GITHUB_TOKEN or GH_TOKEN); never the token
	GitHubTokenMask string `json:"githubTokenMask,omitempty"`
	GitHubTokenFrom string `json:"githubTokenFrom,omitempty"`
	// the token set in Settings was refused by GitHub (401): it is still
	// shown, masked, while requests go without a token (#3926)
	GitHubTokenRefused bool `json:"githubTokenRefused,omitempty"`
	// where other machines reach the gateway while it is shared
	LANURLs []string `json:"lanURLs,omitempty"`
	// LANURLs are a container's own addresses, not the host's: the page
	// offers the one it was opened at instead, or says how to set it
	LANContainer bool `json:"lanContainer,omitempty"`
	// where other containers on this host reach the gateway while magpie
	// runs in one (gateway.ContainerHostURL)
	LANContainerHost string `json:"lanContainerHost,omitempty"`
	// a LazyCat app's domain, which only devices with LazyCat's client
	// reach (gateway.LazyCatURL), and whether the box's LAN addresses are
	// listed too: when not, the page says how the port gets there
	LANLazyCat    string `json:"lanLazyCat,omitempty"`
	LANLazyCatBox bool   `json:"lanLazyCatBox,omitempty"`
	// those of LANURLs at an internet address, which anyone online can
	// reach, not only this network
	LANPublic []string `json:"lanPublic,omitempty"`
	// FX is the dollar-to-yuan rate the cny currency choice shows costs at
	FX fxJSON `json:"fx"`
	// NotifyProblem is why a usage alert set wouldn't be seen: "denied"
	// (notifications turned off for magpie) or "unavailable"
	NotifyProblem string `json:"notifyProblem,omitempty"`
}

// searchAPIJSON is a search API as the Settings page shows it.
type searchAPIJSON struct {
	Vendor string `json:"vendor"`
	Name   string `json:"name"`
	Key    string `json:"key,omitempty"` // masked
	URL    string `json:"url,omitempty"`
	Ready  bool   `json:"ready"`
	// Keys is how many keys it has, Pick how a search picks among them
	// (provider.SearchPick*), and Quota whether what each has left can be
	// read (gateway.SearchQuotas)
	Keys  int    `json:"keys,omitempty"`
	Pick  string `json:"pick,omitempty"`
	Quota bool   `json:"quota,omitempty"`
	// Off: switched off, kept but never asked (#2286)
	Off bool `json:"off,omitempty"`
	// Mix: asked together with the others marked so, their pages merged
	// (provider.SearchAPI.Mix, #2845)
	Mix bool `json:"mix,omitempty"`
	// KeyList is each key in its order, masked, on or off, and resting
	// (辰林鸭~ on Discord)
	KeyList []searchKeyJSON `json:"keyList"`
}

// searchKeyJSON is one key of a search API as its list shows it: never
// the key itself, which only Copy and Show ask for.
type searchKeyJSON struct {
	Ref    string `json:"ref"` // provider.SearchKeyRef
	Masked string `json:"masked"`
	Off    bool   `json:"off,omitempty"`
	// Rest is why the gateway asks it last now, RestUntil until when
	// (gateway.SearchKeyRest)
	Rest      string    `json:"rest,omitempty"`
	RestUntil time.Time `json:"restUntil,omitzero"`
}

// searchChoiceJSON is a provider that can search for a model that can't,
// with the model it searches with when none is named, and its models.
type searchChoiceJSON struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Icon      string     `json:"icon,omitempty"`
	Small     string     `json:"small"`
	SmallName string     `json:"smallName,omitempty"`
	Models    []modelRef `json:"models"`
	// Service is a Kimi Code plan, which searches by its search service:
	// named by itself, with no model
	Service bool `json:"service,omitempty"`
	// Own is a Google sign-in or an AI Studio key, which searches for its
	// own models first
	Own bool `json:"own,omitempty"`
	// Search is a ChatGPT account, which searches by the ChatGPT backend's
	// search ("<id>/@search") besides its models
	Search bool `json:"search,omitempty"`
}

type searchVendorJSON struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	KeysURL string `json:"keysURL,omitempty"`
	NeedURL bool   `json:"needURL,omitempty"` // one the user runs
	// KeyOptional: it can be added with no key (You.com's free search, #1626)
	KeyOptional bool `json:"keyOptional,omitempty"`
	// its own address, the one used while no base URL is set (#1580)
	Base string `json:"base,omitempty"`
	// Auth: a plugin's API that signs in as the plugin's provider, taking
	// no key (provider.SearchVendor.Auth)
	Auth *searchAuthJSON `json:"auth,omitempty"`
	// Reads: a plugin's API that reads pages too, which Read pages with
	// can pick (provider.SearchVendor.Reads)
	Reads bool `json:"reads,omitempty"`
}

// searchAuthJSON is the provider a search API signs in as: its name, and
// how many of its accounts are on (0 with none signed in).
type searchAuthJSON struct {
	Name     string `json:"name"`
	SignedIn bool   `json:"signedIn"`
	On       int    `json:"on"`
}

func searchState(s *settingsJSON) {
	names := map[string]string{}
	for _, e := range provider.Served() {
		names[e.ID] = cmp.Or(e.Shown(s.Settings), e.Model)
	}
	s.SearchAPIs, s.SearchVendors = []searchAPIJSON{}, []searchVendorJSON{}
	listed := map[string]bool{} // the search APIs on the list, not switched off
	for _, a := range provider.StoredSearchAPIs() {
		if !a.Off {
			listed[a.Vendor] = true
		}
		j := searchAPIJSON{Vendor: a.Vendor, Name: a.Name(), URL: a.URL, Ready: a.Ready(), Keys: len(a.Keys()), Pick: a.Pick, Quota: gateway.CanReadSearchQuota(a), Off: a.Off, Mix: a.Mix}
		if a.Key != "" {
			j.Key = a.MaskedKey()
		}
		j.KeyList = []searchKeyJSON{}
		for _, k := range a.SearchKeys() {
			kj := searchKeyJSON{Ref: provider.SearchKeyRef(k.Key), Masked: provider.MaskSearchKey(k.Key), Off: k.Off}
			if !k.Off {
				kj.Rest, kj.RestUntil = gateway.SearchKeyRest(a.Vendor, k.Key)
			}
			j.KeyList = append(j.KeyList, kj)
		}
		s.SearchAPIs = append(s.SearchAPIs, j)
	}
	// the providers whose sign-in a search API on the list searches with
	// (agy-cli's agy): they search the web, as that API, so they aren't
	// named among the left out, though no model of theirs searches by
	// itself (Kayphoon on Discord)
	apiSearches := map[string]bool{}
	for _, v := range provider.AllSearchVendors() {
		j := searchVendorJSON{ID: v.ID, Name: v.Name, KeysURL: v.KeysURL, NeedURL: v.WantsURL(), KeyOptional: v.KeyOptional, Base: v.Base}
		s.SearchVendors = append(s.SearchVendors, j)
	}
	s.SearchProvider = gateway.Searcher()
	s.SearchAuto, s.SearchUnused = gateway.AutoSearcher(), gateway.SearcherUnused()
	s.SearchEfforts, s.SearchEffortNow = gateway.SearchEfforts(), gateway.SearchEffortNow()
	if f, ok := gateway.SearcherFailed(); ok {
		s.SearchFailed = &searchFailedJSON{Searcher: f.Searcher, Why: f.Why, NothingFound: f.NothingFound, NotSearched: f.NotSearched, Instead: f.Instead, At: f.At}
	}
	s.SearchChoices = []searchChoiceJSON{}
	for _, c := range gateway.Searchers() {
		p := c.Provider
		j := searchChoiceJSON{ID: p.ID, Name: p.Name, Icon: p.Icon, Small: c.Small, SmallName: names[p.ID+"/"+c.Small], Models: []modelRef{}, Service: c.Service, Own: c.Own, Search: c.Search}
		for _, m := range c.Models {
			id := p.ID + "/" + m.ID
			j.Models = append(j.Models, modelRef{ID: id, Name: cmp.Or(names[id], m.Name, m.ID), Provider: p.ID, PName: p.Name, Icon: p.Icon})
		}
		shownRefs(s.Settings, j.Models)
		s.SearchChoices = append(s.SearchChoices, j)
	}
	for _, p := range gateway.RelaysSaidToSearch() {
		s.SearchRelays = append(s.SearchRelays, p.Name)
	}
	for _, p := range provider.All() {
		if p.On() && !apiSearches[p.ID] && !slices.ContainsFunc(s.SearchChoices, func(c searchChoiceJSON) bool { return c.ID == p.ID }) && !slices.Contains(s.SearchRelays, p.Name) {
			s.SearchLeftOut = append(s.SearchLeftOut, p.Name)
		}
	}
}

// searchFailedJSON is gateway.SearchFailure as Settings shows it.
type searchFailedJSON struct {
	Searcher     string    `json:"searcher"`
	Why          string    `json:"why,omitempty"`
	NothingFound bool      `json:"nothingFound,omitempty"`
	NotSearched  bool      `json:"notSearched,omitempty"`
	Instead      string    `json:"instead,omitempty"` // who, named after it, searched in its place
	At           time.Time `json:"at"`
}

// loginState is whether magpie opens at login, as the system will act on
// it. A var for the tests: the real one asks the user's own system.

func settingsState() settingsJSON {
	s := settingsJSON{Settings: settings.Load(), Version: Version, Dir: tilde(settings.Dir()), Portable: settings.Portable() != "", Gateway: gateway.URL()}
	s.AddrEnv = os.Getenv("MAGPIE_ADDR")
	s.NameEnv = settings.EnvName()
	s.Log = tilde(applog.Current())
	s.PanelKeys = panelKeysState()
	s.OnNetwork = gateway.OnNetwork()
	s.InContainer = s.OnNetwork && gateway.InContainer()
	if list, env := gateway.AllowIPs(); env {
		s.AllowIPsEnv, s.AllowIPsFromEnv = os.Getenv(gateway.AllowIPsEnv), list
	}
	if s.LAN || s.OnNetwork || s.MTLS {
		s.MTLSCerts, s.MTLSErr = mtlsCerts()
	}
	s.JoinOn = access.JoinOn()
	if s.LAN || gateway.OnNetwork() {
		s.PublicURL = gateway.PublicURL()
		s.PublicKind = gateway.URLKind(s.PublicURL)
	}
	s.WSL = runtime.GOOS == "windows"
	s.GPU = gpuRow()
	s.ImageReader = imgmask.Available()
	s.Web = webPage.Load()
	s.RequestTextHidden = gateway.HidesRequestText()
	s.GatewayPaused = pausedNow()

	s.LANKey = "" // the retained credential belongs on disk, not in UI state
	// the GitHub token, masked, and where the library's requests take one
	// from: Settings, or the environment variable named
	s.GitHubToken = ""

	s.FX = costFX(s.Settings)
	if (s.UsageAlert > 0 || s.BalanceAlert > 0 || s.ResetReminder > 0 || s.TurnDoneAlert > 0) && notifyProblem != nil {
		s.NotifyProblem = notifyProblem()
	}
	s.ProxyNow, s.ProxySource = netproxy.Describe()
	s.Settings.Proxies, s.SavedProxies = nil, savedProxies() // passwords stay on disk

	s.VisionAuto, s.VisionModels, s.VisionMissing = gateway.AutoVision(), []modelRef{}, gateway.VisionMissing()
	s.VisionEfforts, s.VisionEffortNow = gateway.VisionEfforts(), gateway.VisionEffortNow()
	// the pickers below offer each provider's models the newest first
	// (elis_pina on X)
	newest := provider.NewestFirst(provider.Served())
	for _, e := range newest {
		if e.Images && (e.ImageInput == nil || *e.ImageInput) && (e.Group != "" || e.Provider.Ready()) {
			m := modelRef{ID: e.ID, Name: e.Name, Provider: e.Provider.ID, PName: e.Provider.Name, Icon: e.Provider.Icon}
			if e.Group != "" {
				m.Provider, m.PName = "", e.Group
			}
			s.VisionModels = append(s.VisionModels, m)
		} else if e.Group == "" && !e.Images && e.ImageInput == nil && e.Provider.AddedByAddress() && e.Provider.Ready() &&
			!slices.Contains(s.VisionNotMarked, cmp.Or(e.Provider.Name, e.Provider.ID)) {
			// unknown, not answered: one its list or the user said no to
			// (ModelImages) isn't counted
			s.VisionNotMarked = append(s.VisionNotMarked, cmp.Or(e.Provider.Name, e.Provider.ID))
		}
	}
	s.MaskingSet, s.MaskingPrint = masking.ExportText(s.Settings), masking.Fingerprint(s.Settings)
	s.TitleModels, s.MaskRouteModels = []modelRef{}, []modelRef{}
	// only a provider or a group set to go unmasked can take one (most have none)
	unmaskedAny := slices.ContainsFunc(provider.All(), provider.Provider.SkipsRedaction) ||
		slices.ContainsFunc(provider.Groups(), func(g provider.Group) bool { return g.Redact == provider.RedactOff })
	s.UnmaskedProviders = []modelRef{}
	for _, p := range provider.All() {
		if p.SkipsRedaction() {
			s.UnmaskedProviders = append(s.UnmaskedProviders, modelRef{ID: p.ID, Name: p.Name, Provider: p.ID, PName: p.Name, Icon: p.Icon})
		}
	}
	for _, pat := range s.DisabledModels {
		if s.DisabledHits == nil {
			s.DisabledHits = map[string][]string{}
		}
		s.DisabledHits[pat] = provider.DisabledHits(pat)
	}
	for _, e := range newest {
		if e.Group != "" || e.Provider.Ready() && !e.Provider.DecideOnly() {
			m := modelRef{ID: e.ID, Name: e.Name, Provider: e.Provider.ID, PName: e.Provider.Name, Icon: e.Provider.Icon}
			if e.Group != "" {
				m.Provider, m.PName = "", e.Group
			}
			s.TitleModels = append(s.TitleModels, m)
			if (e.Group != "" || e.Provider.SkipsRedaction()) && unmaskedAny && gateway.MaskRoute(e.ID) {
				s.MaskRouteModels = append(s.MaskRouteModels, m)
			}
		}
	}
	shownRefs(s.Settings, s.VisionModels)
	shownRefs(s.Settings, s.TitleModels)
	s.TranslateAuto, _ = translateAuto()
	s.TranslateMissing = translateMissing(s.Translate)
	s.GroupDraftMissing = translateMissing(s.GroupDraft)
	shownRefs(s.Settings, s.MaskRouteModels)
	searchState(&s)
	s.ImageGenAuto, s.ImageGenModels, s.ImageGenMissing = gateway.AutoDrawer(), []modelRef{}, gateway.DrawerMissing()
	for _, p := range provider.All() {
		if !p.On() || p.DecideOnly() {
			continue
		}
		// those unticked in its editor left out, but the one picked here
		// (321sssrt on X): a hidden pick still draws, and shows as picked
		for _, m := range catalog.NewestFirst(gateway.Drawers(p)) {
			if p.DrawerHidden(m.ID) && gateway.ListedDrawer(s.ImageGen) != p.ID+"/"+m.ID {
				continue
			}
			name := m.Name
			if name == "" {
				name = m.ID
			}
			s.ImageGenModels = append(s.ImageGenModels, modelRef{ID: p.ID + "/" + m.ID, Name: name, Provider: p.ID, PName: p.Name, Icon: p.Icon, VendorPicks: gateway.VendorPicksDrawer(p)})
		}
	}
	// the routing groups with a member that draws (7up6666 on X): a
	// group picked here draws on its members in its routing's order. One
	// of image models only isn't served to agents (jzw690 on X), so it is
	// listed from the groups themselves
	listed := map[string]bool{}
	for _, e := range provider.Served() {
		if e.Group != "" && gateway.GroupDraws(e.ID) {
			listed[e.ID] = true
			s.ImageGenModels = append(s.ImageGenModels, modelRef{ID: e.ID, Name: e.Name, PName: e.Group})
		}
	}
	for _, g := range provider.Groups() {
		if ref := g.Ref(); !g.Hidden && !g.Disabled && !listed[ref] && gateway.GroupDraws(ref) {
			s.ImageGenModels = append(s.ImageGenModels, modelRef{ID: ref, Name: cmp.Or(g.Name, g.ID), PName: g.ID})
		}
	}
	shownRefs(s.Settings, s.ImageGenModels)
	if v := gateway.ListedDrawer(s.ImageGen); v != s.ImageGen {
		s.ImageGenShown = v
	}
	s.ImageGenHidden = gateway.DrawerHidden(s.ImageGen)
	s.VideoGenAuto, s.VideoGenModels, s.VideoGenMissing = gateway.AutoVideomaker(), []modelRef{}, gateway.VideomakerMissing()
	for _, p := range provider.All() {
		if !p.On() || p.DecideOnly() {
			continue
		}
		// one unticked in its editor is left out, but the one picked here
		for _, m := range catalog.NewestFirst(gateway.Videomakers(p)) {
			if p.VideomakerHidden(m.ID) && s.VideoGen != p.ID+"/"+m.ID {
				continue
			}
			s.VideoGenModels = append(s.VideoGenModels, modelRef{ID: p.ID + "/" + m.ID, Name: cmp.Or(m.Name, m.ID), Provider: p.ID, PName: p.Name, Icon: p.Icon})
		}
	}
	shownRefs(s.Settings, s.VideoGenModels)
	s.SpeechToTextAuto, s.SpeechToTextMissing, s.SpeechToTextModels = gateway.FirstServing(catalog.ServesTranscription), gateway.AudioMissing(catalog.ServesTranscription), audioRefs(catalog.ServesTranscription, s.SpeechToText)
	s.TextToSpeechAuto, s.TextToSpeechMissing, s.TextToSpeechModels = gateway.FirstServing(catalog.ServesSpeech), gateway.AudioMissing(catalog.ServesSpeech), audioRefs(catalog.ServesSpeech, s.TextToSpeech)
	shownRefs(s.Settings, s.SpeechToTextModels)
	shownRefs(s.Settings, s.TextToSpeechModels)
	// the Codex subagents row's warning: magpie's multi-agent V1 doesn't reach
	// Codex where its own multi_agent_v2 is on in the config magpie routes, and
	// magpie writes nothing there — the setting is the user's to turn off
	// (#141). Shown on every read, so the row carries it after a reload too.
	return s
}

// latest is the latest of ts, nil when there is none.
func latest(ts map[string]time.Time) *time.Time {
	var out *time.Time
	for _, t := range ts {
		if out == nil || t.After(*out) {
			out = &t
		}
	}
	return out
}

// onDock puts the app in the Mac's Dock or takes it out as the settings say,
// when the Settings page changes them; set by the process that has the app.
var onDock func(settings.Settings)

// assetTypes are the page's own files' types. The file server takes them
// from Windows' registry, which another program may have changed — an SVG
// served as something else draws no icon.
var assetTypes = map[string]string{
	".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".mjs": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
	".json": "application/json", ".svg": "image/svg+xml", ".png": "image/png",
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".ico": "image/x-icon", ".webm": "video/webm", ".mp4": "video/mp4",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf",
	".txt": "text/plain; charset=utf-8", ".map": "application/json", ".wasm": "application/wasm",
}

// assetType is the type a file of magpie's own (or a plugin page's) is
// served as, from assetTypes: "" for one it doesn't name.
func assetType(name string) string { return assetTypes[strings.ToLower(path.Ext(name))] }

// servedAs sets name's type on rw before http.ServeContent looks at the name.
// Asked for a type, the mime package reads and parses the system's whole
// table (/etc/apache2/mime.types, ~18,000 allocations) and keeps it for
// good: ~2 MB of an idle tray magpie's live heap, from its first page.
// And the system's table (Windows' registry, which another program may
// have changed) never decides how the page's own files are read.
func servedAs(rw http.ResponseWriter, name string) {
	if t := assetType(name); t != "" && rw.Header().Get("Content-Type") == "" {
		rw.Header().Set("Content-Type", t)
	}
}

// revalidated serves the page's own files to be asked for again each time,
// by their content's hash: an embedded file has no date, so they went out
// with nothing to check them by, and a cache in front of `magpie web` (a
// proxy, a CDN, a tunnel's) could keep an older version's app.js under the
// new index.html after an update: a page without what that version added,
// such as the request archive switch (Jorben on Discord). An unchanged
// file is a 304.
//
// The page itself names each of its scripts and styles with its content's
// hash (app.js?v=…), so a cache that kept a file from before these headers
// were sent, and goes on serving it whatever magpie says now, is never asked
// for it again: a Docker user behind an HTTPS proxy had v0.1.630's page run
// v0.1.582's app.js and routing.js (incognito and a hard refresh alike),
// whose first lines looked for an element the page no longer had, and the
// page was blank under its tabs.
func revalidated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		servedAs(rw, name)
		sum, page, ok := staticSum(name, r.URL.Path == "/")
		if !ok {
			next.ServeHTTP(rw, r)
			return
		}
		rw.Header().Set("ETag", `"`+hex.EncodeToString(sum[:12])+`"`)
		rw.Header().Set("Cache-Control", "no-cache")
		// a file asked for by the address the page names it by, its
		// content's hash, is the same at that address for good: a browser
		// keeps it and doesn't ask again, which a slow link to `magpie web`
		// feels at every load (akic404 on Discord). Another version's hash,
		// or none, is asked for again as before.
		if v := r.URL.Query().Get("v"); v != "" && v == hex.EncodeToString(sum[:6]) {
			rw.Header().Set("Cache-Control", "max-age=31536000, immutable")
		}
		if r.URL.Path == "/" {
			rw.Header().Set("Content-Type", "text/html; charset=utf-8")
			http.ServeContent(rw, r, "index.html", time.Time{}, bytes.NewReader(page))
			return
		}
		next.ServeHTTP(rw, r)
	})
}

// pageFile is a script or stylesheet of the page's own, named in it: one
// of the page's, or of a built-in plugin's under plugins/<id>/.
var pageFile = lazyre.New(`(src|href)="([A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*\.(?:js|css))"`)

// versionedPage is the page with each of its own scripts and stylesheets
// named with its content's hash; boot.js, which the API writes, is named
// with the version serving the page instead: a page left open when magpie
// updates itself reloads once its version differs (servedAnew), and a
// browser may answer that reload from its memory cache with the boot.js of
// the version before, whose pageVersion then never matches and reloads for
// ever. The version in its address makes the reload ask for a new one.
// staticSum is the sha256 of a static file, or with root of the page as
// versionedPage names its files, and that page: made once in a build,
// whose files never change (staticFixed). Each load read every file
// whole and hashed it again, the page's scripts twice, ~17 MB of a page
// load with app.js alone over a megabyte (#2278). ok is false for a file
// that can't be read, which isn't kept.
func staticSum(name string, root bool) (sum [32]byte, page []byte, ok bool) {
	key := name
	if root {
		key = "/"
	}
	if staticFixed {
		if v, hit := staticSums.Load(key); hit {
			a := v.(staticFile)
			return a.sum, a.page, true
		}
	}
	if root {
		b, err := fs.ReadFile(staticFS(), name)
		if err != nil {
			return sum, nil, false
		}
		page = versionedPage(b)
		sum = sha256.Sum256(page)
	} else {
		// hashed as it is read: ReadFile copied each file whole, ~10 MB
		// of the UI's files on a launch's first page load
		f, err := staticFS().Open(name)
		if err != nil {
			return sum, nil, false
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return sum, nil, false
		}
		h.Sum(sum[:0])
	}
	if staticFixed {
		staticSums.Store(key, staticFile{sum, page})
	}
	return sum, page, true
}

// staticSums are staticSum's answers by name ("/" for the page).
var staticSums sync.Map

type staticFile struct {
	sum  [32]byte
	page []byte
}

func versionedPage(page []byte) []byte {
	return pageFile.ReplaceAllFunc(page, func(m []byte) []byte {
		g := pageFile.FindSubmatch(m)
		if string(g[2]) == "boot.js" {
			return []byte(fmt.Sprintf(`%s="boot.js?v=%s"`, g[1], url.QueryEscape(Version)))
		}
		sum, _, ok := staticSum(string(g[2]), false)
		if !ok {
			return m
		}
		return []byte(fmt.Sprintf(`%s="%s?v=%s"`, g[1], g[2], hex.EncodeToString(sum[:6])))
	})
}

// webPage records whether this process hosts the browser UI.
var webPage atomic.Bool

// Handler serves the embedded UI and the JSON API.
// gw is the gateway this process serves, or nil when another magpie has it
// (for now: see startBackend).
func Handler(w Windows, gw *gateway.Server) http.Handler {
	if gw != nil {
		served.Store(gw)
	}
	// magpie web's own page, not the app's served to a browser, which the
	// app's windows share their settings state with
	if ownWeb(w) {
		webPage.Store(true)
	}
	mux := http.NewServeMux()
	page := devPage(revalidated(http.FileServer(http.FS(staticFS()))))
	markRoutes(mux, page)
	mux.Handle("/", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {

		page.ServeHTTP(rw, r)
	}))
	devRoutes(mux)

	appearanceRoutes(mux)
	// the app's page closed or hidden: what its pages keep goes soon
	// (awayPage); a write of nothing, so held's Changed passes it by
	mux.HandleFunc("POST /api/page-away", func(rw http.ResponseWriter, r *http.Request) {
		awayPage()
		rw.WriteHeader(http.StatusNoContent)
	})
	// boot.js hands the page the saved language and theme before it paints:
	// they came only with the settings, so the tabs showed English first
	mux.HandleFunc("GET /boot.js", func(rw http.ResponseWriter, r *http.Request) {
		s := settings.Load()
		// and the text size, which the Mac's header measures against the
		// traffic lights
		boot := map[string]any{"lang": s.Lang, "theme": s.Theme, "textSize": s.TextSize, "web": isWeb(w)}
		// and the version that served the page: a browser's page reloads
		// once another answers in its place (visamzh on X), as after its
		// own restart to update (backAsNew)
		boot["version"] = Version
		// and the clock the system shows, 12 or 24 hours, which no webview
		// tells the page (iXerol on X); a browser tab keeps its own
		if !isWeb(w) {
			if hc := systemHourCycle(); hc != "" {
				boot["hourCycle"] = hc
			}
			if loc := systemLocale(); loc != "" {
				boot["locale"] = loc
			}
		}
		if s.Colorblind {
			boot["colorblind"] = true
		}
		if s.ReduceMotion {
			boot["reduceMotion"] = true
		}
		if s.NoBird {
			boot["noBird"] = true
		}
		if s.NoSavings {
			boot["noSavings"] = true
		}
		if s.NoSavingsCard {
			boot["noSavingsCard"] = true
		}
		if s.NoSavingsPanel {
			boot["noSavingsPanel"] = true
		}
		if s.NoGroupSavings {
			boot["noGroupSavings"] = true
		}
		if s.NoGroupTokens {
			boot["noGroupTokens"] = true
		}
		// and the sidebar's groups folded, Plugins' among them, so their
		// pages are away from the first paint (layout.js)
		if f := navFolded(s); len(f) > 0 {
			boot["navFolded"] = f
		}
		// and what this magpie is called (Settings' Name, else MAGPIE_NAME),
		// which a browser tab's title names from the first paint (starballl
		// on X: several deployed, one title)
		if n := settings.InstanceName(s); n != "" {
			boot["name"] = n
		}
		if n := settings.EnvName(); n != "" {
			boot["nameEnv"] = n
		}
		// and the title bar's pin, where the window can be kept on top
		// (ontop.go): shown, and pressed, from the first paint
		if pinnable(w) {
			boot["pin"] = true
			boot["onTop"] = s.OnTop
		}
		// a browser tab keeps its own font choice (fonts.js)
		if !isWeb(w) {
			boot["uiFont"], boot["codeFont"] = s.UIFont, s.CodeFont
			if s.FallbackFont != "" {
				boot["fallbackFont"] = s.FallbackFont
			}
		}
		// and whether this app's webview would crash on a <video> (Linux
		// without gst-plugins-good, webkitPlaysVideo), so the pages show
		// none. Here, not in the settings: the page's settings come from
		// /api/state, which never said it, so the masking demo set its
		// video and the web process aborted (avk458 on X, omarchy)
		if !isWeb(w) && !webkitPlaysVideo() {
			boot["noVideo"] = true
		}
		// and where the gateway listens, so the sidebar's line at its foot
		// is drawn from the start, not held back until providers has come
		// in (#1519's read waits for the agents); only this process's own,
		// for one served by another magpie is the providers' read to find
		if served.Load() != nil {
			side := map[string]any{"url": gateway.URL(), "running": true, "boot": true}
			// and MAGPIE_PUBLIC_URL while other machines are let in, which
			// a page they open (magpie web) shows instead (noahhrreion on
			// Discord: in Docker the line said the container's loopback)
			// and, shared, the addresses other machines use, which the
			// window's line names from the first paint (coeo91 on Discord)
			if s.LAN || gateway.OnNetwork() {
				side["lan"], side["lanURLs"] = true, gateway.LANURLs()
				// in a container they are its own: the line names the host's
				if gateway.ContainerAddrs() {
					side["container"] = true
				}
				if u := gateway.ContainerHostURL(); u != "" {
					side["containerHost"] = u
				}
				if u := gateway.LazyCatURL(); u != "" {
					side["lazyCat"], side["lazyCatBox"] = u, gateway.LazyCatBox()
				}
				if u := gateway.PublicURL(); u != "" {
					side["publicURL"] = u
				}
			}
			boot["sideGateway"] = side
		}
		// on Omarchy the page takes its theme's look before it paints
		if th, ok := omarchyTheme(); ok {
			boot["omarchy"] = th
		}
		// and the accent and wallpaper of the user's own (appearance.go),
		// drawn before the first paint
		boot["look"] = lookKey(s)
		// and the time zone this magpie is set to (Settings' timeZone,
		// JackyFill on X), the page's from the first line: tzshim.js
		// puts Date and Intl in it, after bootPrefs, below
		if s.TimeZone != "" && settings.ValidTimeZone(s.TimeZone) {
			boot["timeZone"] = s.TimeZone
		}
		b, _ := json.Marshal(boot)
		rw.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		rw.Header().Set("Cache-Control", "no-store")
		out := append(append([]byte("window.bootPrefs = "), b...), ";\n"...)
		// a browser tab's title says the name from the first paint, set
		// here so app.js's core carries no code for it (applyPrefs keeps
		// it current); the app's windows keep "magpie"
		if n, ok := boot["name"].(string); ok && isWeb(w) {
			t, _ := json.Marshal(n + " · magpie")
			out = append(append(append(out, "document.title = "...), t...), ";\n"...)
		}
		// and the icons and window colours in the accent (webappmark.go)
		out = append(out, markBoot(markOf(s))...)
		if css := lookCSS(s); css != "" {
			c, _ := json.Marshal(css)
			out = append(out, `(function(){var e=document.createElement("style");e.id="lookCSS";e.textContent=`...)
			out = append(append(out, c...), ";document.head.appendChild(e)})();\n"...)
		}
		if _, ok := boot["timeZone"]; ok {
			if js, err := fs.ReadFile(staticFS(), "tzshim.js"); err == nil {
				out = append(out, js...)
			}
		}
		rw.Write(out)
	})
	// the Omarchy theme as it is now, asked again every few seconds so a
	// theme picked in Omarchy's menu reaches the page at once; null off Omarchy
	mux.HandleFunc("GET /api/omarchy", func(rw http.ResponseWriter, r *http.Request) {
		if th, ok := omarchyTheme(); ok {
			writeJSON(rw, th)
			return
		}
		writeJSON(rw, nil)
	})
	omarchyRoutes(mux, w)
	fontRoutes(mux, isWeb(w), !fonts.Available, fonts.List)
	mux.HandleFunc("GET /api/state", func(rw http.ResponseWriter, r *http.Request) {
		// the panel and its model picker load from here: an account still
		// without its vendor's list (one whose try at start-up failed) is
		// asked again in the background, not only from the Providers page
		provider.FetchNewSoon(8 * time.Second)
		// ?last=1: the state kept from the last read, at once (#1519);
		// null when none is kept
		if r.URL.Query().Get("last") == "1" {
			if s, ok := lastKnown(); ok {
				writeJSON(rw, s)
			} else {
				writeJSON(rw, nil)
			}
			return
		}
		s := state()
		writeJSON(rw, s)
		keepState(s)
	})

	mux.HandleFunc("POST /api/sync", func(rw http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := catalog.Sync(ctx); err != nil {
			fail(rw, err)
			return
		}
		provider.RefreshLists(ctx)
		writeJSON(rw, state())
	})
	providerRoutes(mux, w)
	providerGroupRoutes(mux)
	importRoutes(mux)
	usageRoutes(mux, w)
	callerKeyRoutes(mux)

	restartRoutes(mux, w)
	mtlsRoutes(mux, w)
	joinRoutes(mux)
	libraryRoutes(mux, w)
	httpsRoutes(mux, w)

	cliBehindRoutes(mux)
	configRepairRoutes(mux, !isWeb(w))
	gatewayFixRoutes(mux)
	gatewayPauseRoutes(mux)

	if !isWeb(w) {
		appPageRoutes(mux)

	}
	privacyModelRoutes(mux, w)
	imageReaderRoutes(mux)
	maskingRoutes(mux)

	mux.HandleFunc("GET /api/settings", func(rw http.ResponseWriter, r *http.Request) {
		access.MigrateLegacyLANKeyBestEffort()
		writeJSON(rw, settingsState())
	})
	mux.HandleFunc("POST /api/settings", func(rw http.ResponseWriter, r *http.Request) {
		// read, checked and saved as `magpie settings set` saves (#4745)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			fail(rw, err)
			return
		}
		in, cur, err := settingsapi.Apply(body, isWeb(w))
		if err != nil {
			fail(rw, err)
			return
		}
		if onFonts != nil && (!sameFont(in.UIFont, cur.UIFont) || !sameFont(in.CodeFont, cur.CodeFont) || in.FallbackFont != cur.FallbackFont) {
			onFonts()
		}
		if (in.Dock != cur.Dock || in.DockWindow != cur.DockWindow || in.DockNever != cur.DockNever) && onDock != nil {
			onDock(in)
		}
		// the cards the menu bar shows, any of them (TrayUsage is only the first),
		// how often, with their logos or not (Claude's or Anthropic's), beside the bird or not, as
		// Windows' icon or not, and
		// with their Pace numbers or not, with magpie's totals' cost or not,
		// which of each subscription's windows, and the language the tooltip
		// is in (yi_time), and the currency its totals' cost is in
		if (!slices.Equal(settings.Load().TrayUsages, cur.TrayUsages) || in.TrayUsageEvery != cur.TrayUsageEvery ||
			in.TrayNoLogos != cur.TrayNoLogos || in.TrayAnthropicMark != cur.TrayAnthropicMark || in.TrayNoBird != cur.TrayNoBird || in.TrayNoNumber != cur.TrayNoNumber || in.TrayPace != cur.TrayPace ||
			in.TrayNoCost != cur.TrayNoCost || !maps.EqualFunc(in.TrayWindows, cur.TrayWindows, slices.Equal) || in.Lang != cur.Lang || in.ChineseUnits != cur.ChineseUnits ||
			in.TrayCostIn() != cur.TrayCostIn()) && onTrayUsage != nil {
			onTrayUsage()
		}
		// an alert turned on or moved is looked at now, the Mac asked for its
		// leave to notify as it is turned on (#368)
		if (in.UsageAlert != cur.UsageAlert || in.BalanceAlert != cur.BalanceAlert || in.ResetReminder != cur.ResetReminder || in.TurnDoneAlert != cur.TurnDoneAlert) &&
			(in.UsageAlert > 0 || in.BalanceAlert > 0 || in.ResetReminder > 0 || in.TurnDoneAlert > 0) && onAlerts != nil {
			onAlerts()
		}
		// the tray menu follows the page's language (#301)
		if in.Lang != cur.Lang && onLang != nil {
			onLang()
		}
		// an update check that failed, without the proxy set just now, is
		// tried again through it, not in six hours (#294), and marked so
		// before this answers: the page stops asking on the old error

		// another update channel: the feed is asked again on it, so the
		// version row and the header's Update follow (a download from
		// every version is dropped on Stable, run), unless automatic
		// updates are off and nothing was found

		writeJSON(rw, settingsState())
	})
	// whether usage reads as used or left: the Usage page's toggle and
	// Settings', for every meter and the menu bar alike (#122)
	mux.HandleFunc("POST /api/settings/quota-left", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ On bool }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		changed := s.QuotaLeft != in.On
		s.QuotaLeft = in.On
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		if changed && onTrayUsage != nil {
			onTrayUsage()
		}
		writeJSON(rw, settingsState())
	})
	// when allowances are read: whenever magpie needs them, or only when
	// the user asks (#1518)
	mux.HandleFunc("POST /api/settings/quota-reads", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Reads string `json:"reads"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		s.QuotaReads = in.Reads
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		wakeQuotaEvery() // which holds the background refresh too
		writeJSON(rw, settingsState())
	})
	// how often the allowances are read in the background, 0 for off
	// (Axel Burks on Discord)
	mux.HandleFunc("POST /api/settings/quota-every", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Every int `json:"every"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		s.QuotaEvery = in.Every
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		wakeQuotaEvery()
		writeJSON(rw, settingsState())
	})

	// whether the gateway's /v1/models lists each model by its id without
	// the provider as well (settings.BareModelIDs, love1sbug on X), or
	// with only, by that id alone (BareModelIDsOnly, qQianye on X)
	mux.HandleFunc("POST /api/settings/bare-ids", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ On, Only bool }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := provider.SetBareIDs(in.On, in.Only); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// the load over which a model its plugin says is busy goes behind
	// the others (settings.BusyLoad, axelburks on Discord): 0 for off
	mux.HandleFunc("POST /api/settings/busy-load", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ At int }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		if s.BusyLoad != in.At {
			s.BusyLoad = in.At
			if err := settings.Save(s); err != nil {
				fail(rw, err)
				return
			}
		}
		writeJSON(rw, settingsState())
	})

	// what the routing groups saved, shown or not: {"on"} is Routing
	// savings everywhere (NoSavings), and On brings the small cards back
	// too; {"card"} is the small cards alone (NoSavingsCard), which their
	// × turns off and leaves the Routing groups page's panel be (chen, 12-05);
	// {"panel"} is that panel alone (NoSavingsPanel), its Hide (chen, 12-06),
	// and On brings it back as well; {"groups"} is the line under each
	// group's Tokens row (NoGroupSavings, chen, 12-07), with a row of its
	// own, and On brings it back too: On shows everything Off hid
	// (OnurBennm on X)
	mux.HandleFunc("POST /api/settings/savings", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ On, Card, Panel, Groups *bool }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if in.On == nil && in.Card == nil && in.Panel == nil && in.Groups == nil {
			http.Error(rw, `send "on", "card", "panel" or "groups"`, http.StatusBadRequest)
			return
		}
		s, err := settings.LoadChecked()
		if err != nil {
			fail(rw, err)
			return
		}
		if in.On != nil {
			s.NoSavings = !*in.On
			if *in.On {
				s.NoSavingsCard, s.NoSavingsPanel, s.NoGroupSavings = false, false, false
			}
		}
		if in.Card != nil {
			s.NoSavingsCard = !*in.Card
		}
		if in.Panel != nil {
			s.NoSavingsPanel = !*in.Panel
		}
		if in.Groups != nil {
			s.NoGroupSavings = !*in.Groups
		}
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// whether every routing group's Tokens row is shown (NoGroupTokens,
	// chen on Discord, 12-09): the row's right-click Hide this line and
	// Settings › General › Advanced's Tokens on group cards
	mux.HandleFunc("POST /api/settings/group-tokens", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ On *bool }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if in.On == nil {
			http.Error(rw, `send "on"`, http.StatusBadRequest)
			return
		}
		s, err := settings.LoadChecked()
		if err != nil {
			fail(rw, err)
			return
		}
		s.NoGroupTokens = !*in.On
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// whether a plain open of magpie shows its window (OpenInTray; Alex on
	// Discord): Settings › General › Advanced › Show window when magpie
	// opens, read at the app's next start (plainOpenInTray)
	mux.HandleFunc("POST /api/settings/open-window", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ On *bool }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if in.On == nil {
			http.Error(rw, `send "on"`, http.StatusBadRequest)
			return
		}
		s, err := settings.LoadChecked()
		if err != nil {
			fail(rw, err)
			return
		}
		s.OpenInTray = !*in.On
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})

	// the longest context window any model is told (settings.ContextCap):
	// At 0 takes the cap away; a model's or provider's own window stays
	mux.HandleFunc("POST /api/settings/context-cap", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ At int }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := provider.SetContextCap(in.At); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// whether that longest context also holds a window the user set
	// (settings.ContextCapAll)
	mux.HandleFunc("POST /api/settings/context-cap-mode", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ All bool }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := provider.SetContextCapAll(in.All); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})

	// the models turned off for every request through magpie (#1867), each
	// an id or a glob, the list sent whole
	mux.HandleFunc("POST /api/settings/disabled-models", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Models []string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := provider.SetDisabledModels(in.Models); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// Settings › Proxy's Test (#2076): the address Cloudflare sees a request
	// from through the proxy in force, and without it
	mux.HandleFunc("POST /api/proxy/check", handleProxyCheck)
	proxyRoutes(mux)
	mux.HandleFunc("POST /api/pipelines/check", handlePipelineCheck)
	mux.HandleFunc("POST /api/relay-check", handleRelayCheck)
	// the model each account was answered by (servedcheck.go)
	mux.HandleFunc("POST /api/served/stats", handleServedStats)
	mux.HandleFunc("POST /api/served/check", handleServedCheck)

	// the model an agent's request masking would change goes to as
	// written (jessyoungyu on X): "" masks it as before; else a model whose
	// every route the user set to go unmasked (gateway.MaskRoute)
	mux.HandleFunc("POST /api/settings/redact-route", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		v := strings.TrimSpace(in.Model)
		if v != "" && !gateway.MaskRoute(v) {
			fail(rw, fmt.Errorf("%s can't take requests unmasked: pick a model on this computer or your network whose provider is set to Send requests unmasked, with no fallback elsewhere", v))
			return
		}
		s := settings.Load()
		s.RedactRouteTo = v
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})

	// how large the window and the panel are drawn: Settings' choice and
	// Ctrl/Cmd +, − and 0 in either, set on its own so a key pressed while
	// the Settings page saves something else is never undone by it
	mux.HandleFunc("POST /api/settings/text-size", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Size int }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		s.TextSize = in.Size
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		if w != nil {
			w.SetTextSize(in.Size)
		}
		writeJSON(rw, settingsState())
	})
	// the quick panel's shortcut (panelkey.go): bound in the app first, so
	// one the system refuses is said and not saved, the one before kept
	mux.HandleFunc("POST /api/settings/panel-shortcut", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Shortcut string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		key, err := panelShortcut(in.Shortcut, runtime.GOOS)
		if err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		if key != "" && !panelKeysState().Can {
			fail(rw, errors.New("This desktop doesn't let apps take a shortcut"))
			return
		}
		if onPanelShortcut != nil {
			if err := onPanelShortcut(key); err != nil {
				fail(rw, err)
				return
			}
		}
		was := s.PanelShortcut
		s.PanelShortcut = key
		if err := settings.Save(s); err != nil {
			if onPanelShortcut != nil {
				_ = onPanelShortcut(was) // the saved one bound again
			}
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})

	// (CardsHidden), a client it counts as one of the agents (Count,
	// #1958; As "" counts it on its own again), and a provider whose cards
	// it shows inside another's (Bound; To "" shows them on their own
	// again), and a name and icon for a client magpie doesn't know (Look,
	// from a request's details; Name "" takes them away), in magpie's
	// settings; one not sent stays as it is
	mux.HandleFunc("POST /api/usage/arrange", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Order         *[]string
			PanelHidden   *[]string
			AgentsHidden  *[]string
			CardsHidden   *[]string
			WindowsHidden *[]string
			Count         *struct{ Client, As string }
			Bound         *struct{ From, To string }
			Look          *struct{ Client, Name, Icon string }
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		if in.Count != nil {
			m, err := countClient(s.ClientAgents, in.Count.Client, in.Count.As)
			if err != nil {
				fail(rw, err)
				return
			}
			s.ClientAgents = m
		}
		if in.Look != nil {
			m, err := lookClient(s.ClientLooks, in.Look.Client, in.Look.Name, in.Look.Icon)
			if err != nil {
				fail(rw, err)
				return
			}
			s.ClientLooks = m
		}
		if in.Bound != nil {
			m, err := bindUsage(s.UsageBound, in.Bound.From, in.Bound.To)
			if err != nil {
				fail(rw, err)
				return
			}
			s.UsageBound = m
		}
		if in.Order != nil {
			s.UsageOrder = *in.Order
		}
		if in.PanelHidden != nil {
			s.PanelUsageHidden = *in.PanelHidden
		}
		if in.AgentsHidden != nil {
			s.UsageAgentsHidden = *in.AgentsHidden
		}
		if in.CardsHidden != nil {
			s.UsageCardsHidden = *in.CardsHidden
		}
		if in.WindowsHidden != nil {
			s.UsageWindowsHidden = *in.WindowsHidden
		}
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		// the menu bar leaves out what the Overview hides (trayShown): it
		// follows a card hidden or shown again at once
		if (in.CardsHidden != nil || in.WindowsHidden != nil) && onTrayUsage != nil {
			onTrayUsage()
		}
		writeJSON(rw, settingsState())
	})

	mux.HandleFunc("POST /api/settings/lan", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ On, NewKey bool }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		// the agents reaching the gateway now: one in a WSL distro under NAT
		// is given the sharing key, which this changes
		if err := access.ConfigureLAN(in.On, in.NewKey); err != nil {
			fail(rw, err)
			return
		}
		if gw := served.Load(); gw != nil {
			if err := gw.Relisten(); err != nil {
				fail(rw, err)
				return
			}
		}
		out := settingsState()
		writeJSON(rw, out)
	})
	// a tunnel or proxy on this computer (cloudflared, Tailscale Funnel)
	// answered with a gateway key while sharing is off; the gateway stays
	// on loopback, so nothing listens anew
	mux.HandleFunc("POST /api/settings/tunnels", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ On bool }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := settings.SetTunnels(in.On); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// a key asked of this computer's own callers too (mrchi110108 on X),
	// or no longer: every agent magpie connected is set again with the key
	// it sends now, and billion-context's recipe with them
	mux.HandleFunc("POST /api/settings/localkey", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ On bool }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		rekeyed, err := library.SetKeyHere(in.On)
		if err != nil {
			fail(rw, err)
			return
		}
		out := settingsState()
		if rekeyed != nil {
			out.Rekeyed = rekeyed.Error()
		}
		writeJSON(rw, out)
	})
	// the web pages that may call the gateway from a browser (#1051), as
	// their origins; none takes them all away
	mux.HandleFunc("POST /api/settings/cors", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Origins []string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		origins, err := settings.CleanOrigins(in.Origins)
		if err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		s.CORSOrigins = origins
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// the allow list (lc on Discord): the addresses other computers may
	// reach magpie from, as IPs and CIDR ranges; none lets every address in.
	// One that would shut out the page saving it (magpie web, opened from
	// another computer) is refused, and so is any while MAGPIE_ALLOW_IPS
	// sets the list.
	mux.HandleFunc("POST /api/settings/allowips", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ IPs []string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if _, env := gateway.AllowIPs(); env {
			fail(rw, fmt.Errorf("%s sets the allow list; change it there", gateway.AllowIPsEnv))
			return
		}
		list, err := settings.CleanAllowIPs(in.IPs)
		if err != nil {
			fail(rw, err)
			return
		}
		if addr, out := gateway.KeepsOut(list, r); out {
			fail(rw, fmt.Errorf("that allow list would shut out %s, the address this page is open from: add it first", addr))
			return
		}
		s, err := settings.LoadChecked()
		if err != nil {
			fail(rw, err)
			return
		}
		s.AllowIPs = list
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// the gateway's port (Magic_zero on Discord), set on its own: it moves
	// the gateway and every agent connected to it
	mux.HandleFunc("POST /api/settings/port", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Port int }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		res, err := setPort(in.Port)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"settings": settingsState(), "port": res})
	})
	// the user's own masking rules, all of them each time: set on their own,
	// so a pattern that doesn't compile is said and the rest are kept (#195)
	mux.HandleFunc("POST /api/settings/redact-rules", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Rules []redact.Rule }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		s.RedactRules = in.Rules
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// one masking rule changed in place (nf1qaz2w on Discord): the rule at
	// At, which must still be Was, becomes Rule, checked as an added one is.
	// A rule that can't be used is said and every rule is kept as it was.
	mux.HandleFunc("POST /api/settings/redact-rule", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			At   int         `json:"at"`
			Was  redact.Rule `json:"was"`
			Rule redact.Rule `json:"rule"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		next, err := editRedactRule(s.RedactRules, in.At, in.Was, in.Rule)
		if err != nil {
			fail(rw, err)
			return
		}
		s.RedactRules = next
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// what is done with a value of a kind found, other than masking it
	// (warn, block), all of them each time (#1977)
	mux.HandleFunc("POST /api/settings/redact-actions", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Actions map[string]string `json:"actions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		s.RedactActions = in.Actions
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// the values masking lets go as written, all of them each time (#1977)
	mux.HandleFunc("POST /api/settings/redact-allow", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Allow []string `json:"allow"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		s := settings.Load()
		s.RedactAllow = in.Allow
		if err := settings.Save(s); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})

	// the config folder only: the page names no path, so it can't open others
	mux.HandleFunc("POST /api/settings/reveal", func(rw http.ResponseWriter, r *http.Request) {
		if err := w.OpenFolder(settings.Dir()); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	// the app's log folder (applog), from Settings › About's Log row; the
	// page names no path here either
	mux.HandleFunc("POST /api/settings/log/reveal", func(rw http.ResponseWriter, r *http.Request) {
		path := applog.Current()
		if path == "" {
			fail(rw, errors.New("this magpie writes no log file"))
			return
		}
		if err := w.OpenFolder(filepath.Dir(path)); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	// the folder of the reports saved of requests held too long before
	// routing (gateway.HeldDir), from such a request's row on Routing
	mux.HandleFunc("POST /api/gateway/held/reveal", func(rw http.ResponseWriter, r *http.Request) {
		dir := gateway.HeldDir()
		if err := os.MkdirAll(dir, 0o700); err != nil {
			fail(rw, err)
			return
		}
		if err := w.OpenFolder(dir); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	// the agents a quit would cut off, for its question (quitask.go)
	mux.HandleFunc("POST /api/window/{action}", func(rw http.ResponseWriter, r *http.Request) {
		switch r.PathValue("action") {
		case "hide":
			w.HidePanel()
		case "main":
			w.ShowMain(mainView(r.URL.Query()))
		case "ontop":
			// the title bar's pin (ontop.go)
			on := r.URL.Query().Get("on") == "1"
			if err := pinMain(w, on); err != nil {
				fail(rw, err)
				return
			}
			writeJSON(rw, map[string]bool{"onTop": on})
			return
		case "quit":
			// the question's "Don't ask again" (noAsk=1, zhujiu on
			// Discord) is saved before the quit; a save that fails keeps
			// magpie open, saying why
			if r.URL.Query().Get("noAsk") == "1" {
				if err := settings.SetQuitNoAsk(true); err != nil {
					fail(rw, err)
					return
				}
			}
			// the user's Quit asks first while agents are connected
			// (quitask.go); the question's own Quit is now=1
			if a, ok := w.(quitAsker); ok && r.URL.Query().Get("now") == "" {
				go a.AskQuit()
			} else {
				w.Quit()
			}
		case "fit":
			if h, g, ok := parseFit(r.URL.Query()); ok {
				w.FitPanel(h, g)
			}
		case "tint":
			if c, ms, ok := parseTint(r.URL.Query()); ok && w.TintPanel(c, ms) {
				writeJSON(rw, map[string]bool{"ok": true})
				return
			}
		case "titlebar":
			if c, _, ok := parseTint(r.URL.Query()); ok && w.TintTitleBar(c, r.URL.Query().Get("dark") == "1") {
				writeJSON(rw, map[string]bool{"ok": true})
				return
			}
		}
		rw.WriteHeader(http.StatusNoContent)
	})

	ramAPI(mux)
	speedsAPI(mux)
	modelPriceRoutes(mux)
	devListen(mux)
	return noFramedAPI(held(mux))
}

// noFramedAPI turns away a request for /api that no page of the window's
// own makes (apiFramed): a plugin's page in its frame among them.
func noFramedAPI(h http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if apiFramed(r) {
			http.Error(rw, "magpie's API answers magpie's own window only", http.StatusForbidden)
			return
		}
		h.ServeHTTP(rw, r)
	})
}

// held has a page's reads share one build of the catalog, which every row
// resolving its model rebuilt (provider.Hold): /api/state took 4s with a
// few hundred models. A write shares it too: a save answers with the whole
// state it wrote — every group's members, every model's facts — and that
// was a build per look-up, seconds on a slow disk. The write's own
// catalog.Touched drops what is held as it happens, so the answer is never
// what was read before it, and the request leaves nothing held for the next.
func held(h http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		api := strings.HasPrefix(r.URL.Path, "/api/")
		if api {
			defer provider.Hold()()
			// and the files read, not looked at again for each look-up
			defer filememo.Hold()()
		}
		if strings.HasPrefix(r.URL.Path, "/api/usage") {
			// and what the read threw away goes back once the page rests
			defer readingPage()()
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.URL.Path != "/api/page-away" && r.URL.Path != "/api/page" {
			// anything that may have written drops what was held, once it
			// has answered with it (a page's word of input writes nothing,
			// nor does a way-out lookup, which Claude's editor makes as it
			// opens and whose result the providers' rows read live: #8072,
			// nor the Plugins page's opening counted, which no list reads:
			// #7605).
			// A GET writes nothing, under /api or not: the page's own
			// files, icons and logos each dropped every provider's, agent's
			// and catalog's lists, ~90 a page open, and the next read
			// built them all again (#2278)
			defer provider.Changed()
		}
		h.ServeHTTP(rw, r)
	})
}

// stateSettings is s without the credentials Settings' own read keeps on
// disk (settingsState), for /api/state, which is polled, and the start's
// read of the last one (lastKnown), which puts today's settings in it
func stateSettings(s settings.Settings) settings.Settings {

	s.Proxies, s.LANKey, s.GitHubToken = nil, "", ""
	return s
}

func state() stateJSON {
	s := stateJSON{Catalog: catalog.Source(), Settings: settings.Shared()} // only encoded, never changed
	s.Settings = stateSettings(s.Settings)
	// state() is asked for after nearly every click, so the rate — a
	// network fetch once every TTL — is only worth its rare latency when
	// cny is actually chosen; usd never looks at it
	if s.Settings.Currency != "usd" {
		s.FX = costFX(s.Settings)
	}

	s.ConfigBlocked = configBlocked()
	s.Gateway = gateway.URL()
	if served.Load() == nil {
		s.GatewayOther = gatewayOther.Load()
		s.GatewayHeld = gateway.LastHeld()
	}
	for _, e := range provider.Served() {
		if e.Group == "" {
			s.Served++
		}
	}

	// Retain user-agent labels in Usage and Routing without looking for
	// any installed apps, opening their settings or following profiles.
	for _, a := range agent.Clients() {
		s.Clients = append(s.Clients, clientJSON{ID: a.ID, Name: a.Name, Icon: a.Icon})
	}
	s.Unlisted = unlistedModels()
	s.Recovered = lastgood.Recovered()
	return s

}

// mcpSignInOpened is signInOpened for a sign-in to an MCP server.
type mcpSignInOpened struct {
	mcpauth.State
	OpenError string `json:"openError,omitempty"`
	LinkOnly  bool   `json:"linkOnly,omitempty"`
}

// openMCPSignIn is openSignIn for a sign-in to an MCP server: kept to its
// link when the user keeps sign-in pages to a browser of their own
// (settings.SignInLinkOnly), as an account's is. It opened the page in the
// default browser whatever the setting (hkxhkxhkx on X).
func openMCPSignIn(w Windows, st mcpauth.State) mcpSignInOpened {
	if settings.Shared().SignInLinkOnly {
		return mcpSignInOpened{State: st, LinkOnly: true}
	}
	if u, err := url.Parse(st.URL); st.URL != "" && (err != nil || !mcpauth.WebURL(u)) {
		// the server named it: only a web page is handed to the system
		return mcpSignInOpened{State: st, OpenError: "not a web page"}
	}
	return mcpSignInOpened{State: st, OpenError: openError(w, st.URL)}
}

// openError opens url in the browser, and says why it didn't open: "" when
// it did, or when there is no url.
func openError(w Windows, url string) string {
	if url == "" {
		return ""
	}
	if err := w.OpenURL(url); err != nil {
		return err.Error()
	}
	return ""
}

func writeJSON(rw http.ResponseWriter, v any) {
	rw.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(rw).Encode(v)
}

func fail(rw http.ResponseWriter, err error) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(http.StatusBadRequest)
	out := map[string]string{"error": err.Error()}
	if permissionDenied(err) {
		if b := configBlocked(); b != "" {
			out["code"], out["blocked"] = "config_blocked", b
		}
	}
	// a proxy's failure magpie can explain (netproxy.Why), said in the
	// reader's language, Go's words beside it
	var why *netproxy.Why
	if errors.As(err, &why) {
		out["code"], out["why"], out["addr"], out["was"], out["now"] = "proxy_why", why.Why, why.Addr, why.Was, why.Now
		if why.Err != nil {
			out["detail"] = redactProxyErr(why.Err.Error())
		}
	}
	// a remote MCP server whose sign-in magpie never got an answer from:
	// the network, said in the reader's language with the way it went,
	// not Go's words alone (CHENGJIAHEGOXIS on X)
	var unreachable *mcpauth.UnreachableError
	if errors.As(err, &unreachable) {
		out["code"], out["host"], out["proxy"] = "unreachable", unreachable.Host, unreachable.Proxy
		out["detail"] = redactProxyErr(unreachable.Err.Error())
		out["error"] = redactProxyErr(out["error"])
		out["said"] = unreachableSaid[unreachable.Proxy != ""]
	}
	if code, said := groupGone(err); code != "" {
		out["code"], out["said"] = code, said
	}
	// a skill's download that broke partway, or that the reader stopped
	// (library/download.go), said in the reader's language
	var partway *library.PartwayError
	if errors.As(err, &partway) {
		out["code"], out["said"], out["detail"] = "download_partway", library.PartwaySaid, partway.Err.Error()
	} else if errors.Is(err, library.ErrCancelled) {
		out["code"], out["said"] = "download_cancelled", "Download cancelled"
	}
	// a text that isn't a group to import (laincatx on X), said in the
	// reader's language
	var share *provider.ShareError
	if errors.As(err, &share) {
		out["code"], out["share"] = "share", share.Why
		out["format"], out["models"] = strconv.Itoa(share.Format), strings.Join(share.Models, ", ")
	}
	if what, ok := webPageSaid(out["error"]); ok && out["said"] == "" {
		out["error"], out["said"], out["what"] = "A proxy in front of magpie answered, not magpie ("+what+")", "A proxy in front of magpie answered, not magpie ({what})", what
	}
	_ = json.NewEncoder(rw).Encode(out)
}

func tilde(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home) {
		return "~" + p[len(home):]
	}
	return p
}

// editRedactRule is rules with the one at at, which must still be was,
// changed to to: tidied and checked as an added rule is, in the same place.
// It is refused when that rule is no longer there (changed or removed
// meanwhile), when to has neither a prefix nor a pattern (taking a rule
// away is Remove), and when to is another rule already listed.
func editRedactRule(rules []redact.Rule, at int, was, to redact.Rule) ([]redact.Rule, error) {
	if at < 0 || at >= len(rules) || rules[at] != was {
		return nil, fmt.Errorf("that masking rule is no longer there: it was changed or removed meanwhile")
	}
	tidy, err := redact.CheckRules([]redact.Rule{to})
	if err != nil {
		return nil, err
	}
	if len(tidy) == 0 {
		return nil, fmt.Errorf("a masking rule needs a prefix or a regular expression")
	}
	for i, o := range rules {
		if i != at && o == tidy[0] {
			return nil, fmt.Errorf("the masking rule %s is there already", o.Kind)
		}
	}
	next := slices.Clone(rules)
	next[at] = tidy[0]
	return next, nil
}

// bindUsage is the user's UsageBound with from's cards shown inside to's
// on the Overview, or on their own again when to is "". One level only: a
// provider is not bound to itself, to one bound on, nor while others are
// shown inside its own card.
func bindUsage(m map[string]string, from, to string) (map[string]string, error) {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == "" {
		return nil, fmt.Errorf("no provider to bind")
	}
	out := maps.Clone(m)
	if out == nil {
		out = map[string]string{}
	}
	if to == "" {
		delete(out, from)
		return out, nil
	}
	if to == from {
		return nil, fmt.Errorf("%s can't be shown inside its own card", from)
	}
	if on, ok := out[to]; ok {
		return nil, fmt.Errorf("%s is shown inside %s already", to, on)
	}
	for k, v := range out {
		if v == from {
			return nil, fmt.Errorf("%s shows %s inside its card", from, k)
		}
	}
	out[from] = to
	return out, nil
}

// countClient is the user's ClientAgents with client counted as the agent
// as (#1958), or on its own again when as is "". Only a client magpie
// doesn't know is counted as another, and only as an agent it knows: an
// agent counted as another would be lost from its own row, and magpie's
// own calls are kept apart from the agents' (#1839).
func countClient(m map[string]string, client, as string) (map[string]string, error) {
	client, as = strings.TrimSpace(client), strings.TrimSpace(as)
	if client == "" {
		return nil, fmt.Errorf("no client to count")
	}
	out := maps.Clone(m)
	if out == nil {
		out = map[string]string{}
	}
	if as == "" {
		delete(out, strings.ToLower(client))
		return out, nil
	}
	if usage.IsAgent(client) || client == "other" || usage.AgentOf(client) == "magpie" || strings.HasPrefix(strings.ToLower(client), "magpie") {
		return nil, fmt.Errorf("%s is counted on its own", client)
	}
	if !usage.IsAgent(as) || as == "magpie" {
		return nil, fmt.Errorf("%s is not an agent magpie knows", as)
	}
	out[strings.ToLower(client)] = as
	return out, nil
}

// lookClient is ClientLooks with client given name and icon, or with its
// look taken away for an empty name. A client magpie names itself (a
// known agent, magpie) takes no look, so a name the user gave can never
// stand over a real agent's. "other" takes one: it is every caller magpie
// couldn't tell apart, and a user whose only such caller is one app of
// theirs names it by that (TJHHHH on Discord); its records stay "other".
// The name is cut at 48 characters; the icon is a picture magpie keeps
// (provider.StoreIcon's "file:…") or none.
func lookClient(m map[string]settings.ClientLook, client, name, icon string) (map[string]settings.ClientLook, error) {
	client, name, icon = strings.TrimSpace(client), strings.Join(strings.Fields(name), " "), strings.TrimSpace(icon)
	if client == "" {
		return nil, fmt.Errorf("no client to name")
	}
	if usage.IsAgent(client) || usage.IsAgent(strings.ToLower(client)) || usage.AgentOf(client) == "magpie" || strings.HasPrefix(strings.ToLower(client), "magpie") {
		return nil, fmt.Errorf("%s is named by magpie", client)
	}
	out := maps.Clone(m)
	if out == nil {
		out = map[string]settings.ClientLook{}
	}
	if name == "" {
		delete(out, client)
		return out, nil
	}
	if r := []rune(name); len(r) > 48 {
		name = strings.TrimSpace(string(r[:48]))
	}
	if icon != "" {
		f := ""
		if name, ok := strings.CutPrefix(icon, "file:"); ok {
			f = provider.IconFile(name)
		}
		if _, err := os.Stat(f); f == "" || err != nil {
			return nil, fmt.Errorf("not an icon magpie keeps: %s", icon)
		}
	}
	out[client] = settings.ClientLook{Name: name, Icon: icon}
	return out, nil
}

// unreachableSaid is what the page says for a remote MCP server magpie
// got no answer from when starting its sign-in, by whether the request
// went through a proxy: an i18n.js key like bunSaid's, with {host},
// {proxy} and {detail} filled from the reply
var unreachableSaid = map[bool]string{
	false: "magpie got no answer from {host}, going direct with no proxy, so the sign-in couldn't start. The server's sign-in isn't the problem: the network between this computer and {host} is. Give magpie a proxy in Settings › Network and sharing, or try another network, then click Sign in again ({detail})",
	true:  "magpie got no answer from {host} through the proxy {proxy}, so the sign-in couldn't start. The server's sign-in isn't the problem: the way to {host} is. Check that the proxy reaches {host}, or pick another in Settings › Network and sharing, then click Sign in again ({detail})",
}

// unlistedModels lists provider.Unlisted for the page.
func unlistedModels() []unlistedJSON {
	es := provider.Unlisted()
	if len(es) == 0 {
		return nil
	}
	in := provider.MemberGroups()
	out := make([]unlistedJSON, 0, len(es))
	set := settings.Shared() // Model IDs as names, read once for the list
	for _, e := range es {
		gs := in[e.ID]
		if gs == nil {
			gs = []string{}
		}
		out = append(out, unlistedJSON{ID: e.ID, Name: e.Shown(set), Provider: e.Provider.Name, Icon: e.Provider.Icon, Groups: gs})
	}
	return out
}
