// Package settingsapi is what the Settings page's save writes: the fields
// POST /api/settings takes from the page, how a value is checked, and the
// save itself. The window's handler and `magpie settings` both save through
// Apply, so a value the CLI sets is checked and kept exactly as one the
// page sets (#4745).
package settingsapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// Apply is POST /api/settings: body read over the settings saved now
// (Merge), checked and saved. It returns what was saved and what was there
// before, for the caller's reactions to a change (the window's Dock, fonts,
// tray menu and alerts). web is a page served to a browser, whose fonts are
// another computer's and never saved.
func Apply(body []byte, web bool) (in, cur settings.Settings, err error) {
	// Unreadable settings are never carried as the defaults (an empty
	// allow list, every address let in): Save would refuse them too.
	cur, err = settings.LoadChecked()
	if err != nil {
		return in, cur, err
	}
	in, err = Merge(body, cur, web)
	if err != nil {
		return in, cur, err
	}
	if err := settings.Save(in); err != nil {
		return in, cur, err
	}
	// whether agents are told every model takes images follows Vision
	// (provider.Described)
	if strings.TrimSpace(in.Vision) != strings.TrimSpace(cur.Vision) {
		catalog.Touched()
	}
	return in, cur, nil
}

// Merge is the settings body sets over cur: the page's own choices from
// body, and everything else as cur has it. It writes nothing.
func Merge(body []byte, cur settings.Settings, web bool) (settings.Settings, error) {
	var in settings.Settings
	dec := json.NewDecoder(bytes.NewReader(body))
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return in, err
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return in, err
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	// the Settings page sends its own choices; how the agents are
	// arranged is the Agents page's, and the window's size its own; both stay as they are.
	// Older pages do not send fonts. An explicit null restores the
	// default, while an omitted field (or a browser save) preserves it.
	if _, sent := fields["uiFont"]; !sent || web {
		in.UIFont = cur.UIFont
	}
	if _, sent := fields["codeFont"]; !sent || web {
		in.CodeFont = cur.CodeFont
	}
	if _, sent := fields["fallbackFont"]; !sent || web {
		in.FallbackFont = cur.FallbackFont
	}
	// and pages from before it do not send how often a refusal is asked
	// again, which null sets back to every one left
	if _, sent := fields["refusalRetries"]; !sent {
		in.RefusalRetries = cur.RefusalRetries
	}
	// nor the longest wait an agent is told (#5371)
	if _, sent := fields["retryAfterCap"]; !sent {
		in.RetryAfterCap = cur.RetryAfterCap
	}
	// nor how long a held stream waits before its 200 (#1421)
	if _, sent := fields["keepHeldAfter"]; !sent {
		in.KeepHeldAfter = cur.KeepHeldAfter
	}
	// nor whether replies ask for a shorter final answer, drawn by the
	// gateway's settings script (#8530)
	if _, sent := fields["conciseOutput"]; !sent {
		in.ConciseOutput = cur.ConciseOutput
	}
	// nor the time zone, saved by its own row (JackyFill on X)
	if _, sent := fields["timeZone"]; !sent {
		in.TimeZone = cur.TimeZone
	}
	// nor whether the masked words match in any case
	if _, sent := fields["redactWordsAnyCase"]; !sent {
		in.RedactWordsAnyCase = cur.RedactWordsAnyCase
	}
	// nor whether they match only as whole words
	if _, sent := fields["redactWordsWhole"]; !sent {
		in.RedactWordsWhole = cur.RedactWordsWhole
	}
	// nor whether request content is shown (llxth1 on X)
	if _, sent := fields["hideRequestText"]; !sent {
		in.HideRequestText = cur.HideRequestText
	}
	// and whether the user turned it on themselves
	if _, sent := fields["showRequestText"]; !sent {
		in.ShowRequestText = cur.ShowRequestText
	}
	// nor whether a key goes as a made-up one of its form
	if _, sent := fields["redactShape"]; !sent {
		in.RedactShape = cur.RedactShape
	}
	// nor what is done with the text in images
	if _, sent := fields["redactImagesOff"]; !sent {
		in.RedactImagesOff = cur.RedactImagesOff
	}
	if _, sent := fields["redactImagesStrict"]; !sent {
		in.RedactImagesStrict = cur.RedactImagesStrict
	}
	// nor how long an image is given to be drawn
	// nor the video model, picked in its own row
	if _, sent := fields["videoGen"]; !sent {
		in.VideoGen = cur.VideoGen
	}
	if _, sent := fields["imageTimeout"]; !sent {
		in.ImageTimeout = cur.ImageTimeout
	}
	// nor the resolution an image is drawn at
	if _, sent := fields["imageResolution"]; !sent {
		in.ImageResolution = cur.ImageResolution
	}
	// nor the model listings are translated with, picked in its own row
	if _, sent := fields["translate"]; !sent {
		in.Translate = cur.Translate
	}
	// nor the yes to translating them with magpie's choice, given where
	// the listings ask
	if _, sent := fields["translateOK"]; !sent {
		in.TranslateOK = cur.TranslateOK
	}
	// nor the model routing groups are drafted with, picked in its own
	// row and in Smart create's preview
	if _, sent := fields["groupDraft"]; !sent {
		in.GroupDraft = cur.GroupDraft
	}
	// nor how long a routing group's classifier is given (#2934)
	if _, sent := fields["classifyTimeout"]; !sent {
		in.ClassifyTimeout = cur.ClassifyTimeout
	}
	// nor what every routing group does that says nothing of its own,
	// which the Routing groups page sets (jiezhengj on Discord)
	if _, sent := fields["groupSink"]; !sent {
		in.GroupSink = cur.GroupSink
	}
	if _, sent := fields["groupFirstToken"]; !sent {
		in.GroupFirstToken = cur.GroupFirstToken
	}
	if _, sent := fields["groupPatience"]; !sent {
		in.GroupPatience = cur.GroupPatience
	}
	// nor whether animations are stilled (#3813)
	if _, sent := fields["reduceMotion"]; !sent {
		in.ReduceMotion = cur.ReduceMotion
	}
	// nor Increase contrast, which pages before it never sent
	if _, sent := fields["contrast"]; !sent {
		in.Contrast = cur.Contrast
	}
	// nor the accent colour, which pages before it never sent
	if _, sent := fields["accent"]; !sent {
		in.Accent = cur.Accent
	}
	// nor what this magpie is called, which pages before it never sent
	// (starballl on X): a page that leaves it out keeps it
	if _, sent := fields["name"]; !sent {
		in.Name = cur.Name
	}
	// nor whether the loading bird is kept off
	if _, sent := fields["noBird"]; !sent {
		in.NoBird = cur.NoBird
	}
	// nor whether what the routing groups saved is shown; and its small
	// cards, which their × keeps away on their own (savings), the Routing
	// groups page's panel, which its Hide does, and each group's saving
	// line, which its Hide this line does, come back when it is turned On:
	// On shows everything Off hid (OnurBennm on X, who turned it Off and
	// On and still missed the lines). The line is set by its own route
	// otherwise, a save of the page never changes it
	if _, sent := fields["noSavings"]; !sent {
		in.NoSavings = cur.NoSavings
	}
	if _, sent := fields["noSavings"]; sent && !in.NoSavings {
		in.NoSavingsCard, in.NoSavingsPanel, in.NoGroupSavings = false, false, false
	} else {
		in.NoSavingsCard, in.NoSavingsPanel, in.NoGroupSavings = cur.NoSavingsCard, cur.NoSavingsPanel, cur.NoGroupSavings
	}
	// nor whether the routing groups' Tokens rows are shown, set by the
	// row's own Hide this line and its row in General's Advanced alone
	in.NoGroupTokens = cur.NoGroupTokens
	// nor whether a plain open of magpie shows its window, set by its row
	// in General's Advanced alone
	in.OpenInTray = cur.OpenInTray
	// nor whether a Quit asks first while agents go through magpie
	// (zhujiu on Discord), which the Quit question sets too
	if _, sent := fields["quitNoAsk"]; !sent {
		in.QuitNoAsk = cur.QuitNoAsk
	}
	// nor whether the pages are drawn on the GPU (Linux), set from its
	// own row
	if _, sent := fields["gpuRendering"]; !sent {
		in.GPURendering = cur.GPURendering
	}
	// nor what a reply's model name says, which they sent as memberModel:
	// a change of it is that, and else the name stays as it is (vendor
	// too, which they can't show). memberModel itself is only ever
	// written beside replyModel (settings' normal).
	if _, sent := fields["replyModel"]; sent {
		in.MemberModel = false
	} else {
		in.ReplyModel = cur.ReplyModel
		if _, sent := fields["memberModel"]; sent && in.MemberModel != (cur.ReplyModel == settings.ReplyMember) {
			in.ReplyModel = settings.ReplyAsked
			if in.MemberModel {
				in.ReplyModel = settings.ReplyMember
			}
		}
		in.MemberModel = false
	}
	// nor whether Requests' In leaves the cache out where its columns are
	// left out (JonahFu on X)
	if _, sent := fields["inUncached"]; !sent {
		in.InUncached = cur.InUncached
	}
	// nor what the allowance cards leave off (Yi_timeL on X)
	if _, sent := fields["cardHide"]; !sent {
		in.CardHide = cur.CardHide
	}
	in.Window, in.WindowMaximised, in.WindowAt = cur.Window, cur.WindowMaximised, cur.WindowAt // the window's own, as it was last resized and moved
	in.OnTop = cur.OnTop                                                                       // and pinned on top, by its title bar's pin (window/ontop)
	// and what other pages keep here: which models an agent is shown, and
	// everything the user said of a model anywhere else in the app, set on
	// its own. The per-model maps are carried whole rather than named one
	// by one, so a map added later is not silently dropped here.
	//
	// HiddenModels, PickedModels and OrderedModels are the other way
	// round — keyed by agent, not by "<provider>/<model>" — so they are
	// not among them, and belong to the Agents page.
	in.Visible, in.HiddenModels, in.OrderedModels = cur.Visible, cur.HiddenModels, cur.OrderedModels
	in.PickedModels = cur.PickedModels           // "only models I pick" (#1337)
	in.PickerTiersHidden = cur.PickerTiersHidden // Claude /model tier rows left out when lineup replaced
	in.PicksJoin = cur.PicksJoin                 // a provider's picks taken in (eiyuuzaki2333)
	in.FastPicks = cur.FastPicks                 // switched in the agents' pickers (#954)
	in.UltraPicks = cur.UltraPicks               // and sent Ultrafast (#1954)
	in.AgentEfforts = cur.AgentEfforts           // picked in an agent's row (#1003)
	settings.CarryPerModel(&in, &cur)
	in.Wallpaper, in.WallpaperShow = cur.Wallpaper, cur.WallpaperShow // set on their own (appearance/wallpaper)
	in.LAN, in.LANKey = cur.LAN, cur.LANKey
	in.LANKeyID = cur.LANKeyID

	in.Port = cur.Port                     // set on its own (port), which moves the gateway
	in.CORSOrigins = cur.CORSOrigins       // set on its own (cors)
	in.AllowIPs = cur.AllowIPs             // set on its own (allowips)
	in.MTLS = cur.MTLS                     // set on its own (mtls)
	in.Tunnels = cur.Tunnels               // set on its own (tunnels)
	in.LocalKey = cur.LocalKey             // set on its own (local-key)
	in.HTTPS = cur.HTTPS                   // set on its own (https)
	in.FetchPrivate = cur.FetchPrivate     // in settings.json only
	in.RouterNote = cur.RouterNote         // set on its own (the Library's servers/hub-note)
	in.RouterAllTools = cur.RouterAllTools // set on its own (the Library's servers/hub-tools)
	in.RouterNoCode = cur.RouterNoCode     // set on its own (the Library's servers/hub-code)
	in.MCPTelemetry = cur.MCPTelemetry     // set on its own (the Library's servers/no-track)
	in.GitHubToken = cur.GitHubToken       // set on its own (github-token), never sent to the page
	in.ProxyCustom = cur.ProxyCustom       // set by settings.Save from the proxy, never by the page
	in.ProxyNames = cur.ProxyNames
	in.Proxies = cur.Proxies                     // set on its own (proxies), the password never sent to the page
	in.RedactRules = cur.RedactRules             // the masking rules, set on their own
	in.RedactModel = cur.RedactModel             // set on its own (privacy-model)
	in.RedactModelName = cur.RedactModelName     // set on its own (privacy-model)
	in.RedactModelScore = cur.RedactModelScore   // set on its own (privacy-model)
	in.RedactModelOff = cur.RedactModelOff       // set on its own (privacy-model)
	in.RedactModelAuto = cur.RedactModelAuto     // set on its own (masking)
	in.RedactModelDir = cur.RedactModelDir       // set on its own (privacy-model's folder)
	in.RedactModelDevice = cur.RedactModelDevice // set on its own (privacy-model's device)
	in.RedactActions = cur.RedactActions         // set on their own (redact-actions)
	in.RedactAllow = cur.RedactAllow             // set on its own (redact-allow)
	in.DisabledModels = cur.DisabledModels       // set on their own (disabled-models, #1867)
	// used or left is the Usage page's toggle as much as Settings', set on its own
	in.QuotaLeft = cur.QuotaLeft
	in.QuotaReads = cur.QuotaReads         // set on its own (quota-reads)
	in.QuotaEvery = cur.QuotaEvery         // set on its own (quota-every)
	in.SearchAll = cur.SearchAll           // set on its own (search-all)
	in.SearchFetch = cur.SearchFetch       // and this (search-fetch)
	in.SearchCount = cur.SearchCount       // and so is this (search-count)
	in.PageReader = cur.PageReader         // and this (page-reader)
	in.UsageOrder = cur.UsageOrder         // the Usage page's, dragged there
	in.NavFolded = cur.NavFolded           // the sidebar's other groups folded (nav/fold)
	in.ProviderGroups = cur.ProviderGroups // the Providers page's own groups (providers/groups)
	// and where its Ungrouped goes among them, folded or not (the same route)
	in.ProviderUngroupedAt, in.ProviderUngroupedFolded = cur.ProviderUngroupedAt, cur.ProviderUngroupedFolded
	// and what the tray panel's Allowances tab leaves out, set there
	in.PanelUsageHidden = cur.PanelUsageHidden
	// and the clients the Usage page's Agents list leaves out, set there
	in.UsageAgentsHidden = cur.UsageAgentsHidden
	// and the allowance cards the Usage page's Overview leaves out, set there
	in.UsageCardsHidden = cur.UsageCardsHidden
	// and the quota rows of a card it leaves out, set there too
	in.UsageWindowsHidden = cur.UsageWindowsHidden
	// and the names models' usage is counted under (magpie model alias)
	in.UsageAliases = cur.UsageAliases
	// and the clears of usage made on the Usage page
	in.UsageCleared = cur.UsageCleared
	// and the clients it counts as agents, set there too (#1958)
	in.ClientAgents = cur.ClientAgents
	// and the names and icons given to clients on the Requests page
	in.ClientLooks = cur.ClientLooks
	// and the providers its Overview shows inside another's card, set there
	in.UsageBound = cur.UsageBound
	// how agents' lists name models, set on its own for the agents to be told
	in.PlainNames, in.PlainOwnNames, in.IDNames, in.ProviderFirst = cur.PlainNames, cur.PlainOwnNames, cur.IDNames, cur.ProviderFirst
	in.AgentSuffix = cur.AgentSuffix   // and each agent's own (agent-suffix)
	in.BareModelIDs = cur.BareModelIDs // set on its own (bare-ids)
	in.BareModelIDsOnly = cur.BareModelIDsOnly
	in.BusyLoad = cur.BusyLoad           // and so is this (busy-load)
	in.FullContext = cur.FullContext     // set on its own (full-context)
	in.DefaultWindow = cur.DefaultWindow // and so is Default window
	in.CompactAt = cur.CompactAt         // and so is the threshold
	in.AgentCompacts = cur.AgentCompacts // and each agent's own (agent-compact)
	// and where in its window each compacts (agent-compact-pct)
	in.AgentCompactPcts = cur.AgentCompactPcts
	in.AgentContexts = cur.AgentContexts // and the windows each is told (agent-contexts)
	in.ContextCap = cur.ContextCap       // and the longest window of every model (context-cap)
	in.ContextCapAll = cur.ContextCapAll // and whether it holds the user's own windows
	// Claude Desktop's list, set in its row on the Agents page
	in.DesktopLongest = cur.DesktopLongest

	// and the model DeepSeek Harness compacts on, set in its row
	in.DshCompactModel = cur.DshCompactModel
	// and the model for requests masking would change (redact-route)
	in.RedactRouteTo = cur.RedactRouteTo
	in.ChinaMirror = cur.ChinaMirror // the Plugins page's, set on its own
	in.NPMRegistry = cur.NPMRegistry // and its npm registry
	// the zones the times of day were typed in: the browser's, sent as
	// clockZone (not a setting), for each this save changes. The CLI
	// sends none, so a time it sets is on this computer's clock.
	// and the text size, which the keyboard changes too (text-size)
	in.TextSize = cur.TextSize
	// and the quick panel's shortcut, set on its own (panel-shortcut)
	in.PanelShortcut = cur.PanelShortcut
	// the Dock choice's reading, which the page never sets: the file's
	// as read (settings.DockSettled), so a save from the page doesn't
	// read its With window as an older file's Hide
	in.DockSettled = cur.DockSettled
	// gateway mode, set on its own (gateway-mode)
	if c := in.Contrast; c != "" && c != settings.ContrastMore && c != settings.ContrastNormal {
		return in, fmt.Errorf("contrast is %q, %q or \"\" (as the system), not %q", settings.ContrastMore, settings.ContrastNormal, c)
	}
	if v := strings.TrimSpace(in.Vision); v != "" && v != "off" && v != cur.Vision {
		if _, _, ok := provider.Resolve(v); !ok {
			return in, fmt.Errorf("no model %s to describe images", v)
		}
	}
	if v := strings.TrimSpace(in.ImageGen); v != "" && v != "off" && v != cur.ImageGen {
		if gateway.DrawerMissingOf(v) != "" {
			return in, fmt.Errorf("no model %s to generate images", v)
		}
	}
	if v := strings.TrimSpace(in.SpeechToText); v != "" && v != "off" && v != cur.SpeechToText && gateway.AudioMissingOf(catalog.ServesTranscription, v) != "" {
		return in, fmt.Errorf("no model %s to turn speech into text", v)
	}
	if v := strings.TrimSpace(in.TextToSpeech); v != "" && v != "off" && v != cur.TextToSpeech && gateway.AudioMissingOf(catalog.ServesSpeech, v) != "" {
		return in, fmt.Errorf("no model %s to read text aloud", v)
	}
	if v := strings.TrimSpace(in.VideoGen); v != "" && v != cur.VideoGen && gateway.VideomakerMissingOf(v) != "" {
		return in, fmt.Errorf("no model %s to make videos", v)
	}
	// the searchers after the one named, set in their own row: a save
	// that doesn't send them (prefsKeep has none) keeps them, and an
	// empty list clears them
	if in.SearcherThen == nil {
		in.SearcherThen = cur.SearcherThen
	}
	// the fallbacks every provider goes on to, set in their own row: kept
	// when a save doesn't send them, cleared by an empty list; one added
	// must be a model or routing group magpie routes to now
	if in.Fallback == nil {
		in.Fallback = cur.Fallback
	}
	for _, v := range in.Fallback {
		if v = strings.TrimSpace(v); v == "" || slices.Contains(cur.Fallback, v) {
			continue
		}
		if !strings.Contains(v, "/") {
			return in, fmt.Errorf("a fallback is a model's id such as deepseek/deepseek-v4, or a routing group's such as group/coding, not %q", v)
		}
		if _, _, ok := provider.FallbackGroup(v); ok {
			continue
		}
		if _, _, ok := provider.ResolveRoute(v); !ok {
			return in, fmt.Errorf("no model or routing group %s to fall back to", v)
		}
	}
	for _, v := range append([]string{in.Searcher}, in.SearcherThen...) {
		if v = strings.TrimSpace(v); v != "" && v != "off" && v != cur.Searcher && !slices.Contains(cur.SearcherThen, v) {
			id, _, _ := strings.Cut(v, "/")
			if !slices.ContainsFunc(gateway.Searchers(), func(c gateway.SearcherChoice) bool { return c.Provider.ID == id }) {
				return in, fmt.Errorf("%s can't search the web for other models", id)
			}
		}
	}
	return in, nil
}
