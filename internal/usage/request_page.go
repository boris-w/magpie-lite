package usage

// The gateway log stores packed rows. Individual pages use the same ledger as exports.

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

type RequestPage struct {
	Rows              []Row
	Sum               Totals
	Total             int
	Agents, Providers []string
	Purposes          []string // all purposes in the period, independent of the selected filter
	CallerKeys        []Group
	Through           Totals
	// Reported are the calls a client told magpie of (#1874), which went
	// straight to their vendor: counted in Sum, apart from gateway calls.
	Reported Totals
	// Accounts are the subscription accounts that answered calls in the
	// period, by provider and account, for the Account filter (#557)
	Accounts []Group
	Bucket   string
	Series   []SeriesPoint
	By       map[string][]Share
	ChartBy  map[string][]Share // the whole period's legend while a day is selected
	// AgentModels is each agent's By["modelAt"], by the agent a filter
	// names it by (ReportedAs): what the same page with that agent picked
	// would have as its By["modelAt"], counted in the same pass. A day's
	// card asked for a page of each agent beside the day's own, a whole
	// build each, every time the day was switched (WaiooT on X).
	AgentModels map[string][]Share
	// Computers are the rows told apart by the computer they were made on,
	// ThisComputer's and each other's by id, of the rows without the
	// filter's computer, and Names what the others are called: none when no
	// other computer's calls were brought here by sync (#542)
	Computers []Share
	Names     map[string]string
	// Speeds are the models of the rows the filter keeps, ranked by the
	// median speed of their requests (speed_rank.go)
	Speeds []ModelSpeed
	// ProviderSpeeds are the same rows' models on each provider they were
	// tried on: speed, first token, and how the tries went (speed_rank.go)
	ProviderSpeeds []ProviderSpeed
	// Heat is the rows by day, as the chart's filter keeps them: only for
	// the heatmap's own period (HeatmapOf)
	Heat *Heatmap
	// Big is the request that wrote the most to the cache, of the rows the
	// filter keeps
	Big BigWrite
	// Tools are the MCP tool calls the filter keeps, by tool, when it
	// keeps those alone (mcpTools)
	Tools []ToolCalls
}

type packedRow struct {
	// at is the row's time in unix ns, and zone its zone in rowZones
	// (Time): a time.Time was 24 of a row's bytes (#2278)
	at int64
	// Varied are the strings of rowVaried, and Shape the chunk's Shapes
	// entry that holds the row's other strings
	Varied [len(rowVaried)]uint32
	Shape  uint32
	// in 32 bits: no call reads or writes 2^31 tokens, and they were
	// 48 of a row's bytes as int64s (#2278); one past it is kept as the
	// most an int32 holds (tokensOf)
	Tokens         [6]int32
	Order, RouteID int64
	Cost, Credits  float64
	// the times of the call, in ms as in Record, kept in 32 bits (msOf):
	// a page holds every row of its period, and they were 36 of a row's
	// 216 bytes as int64s (#2278)
	Millis, TTFT, FirstText    int32
	Sent, Flow, FirstReasoning int32
	Own, Retried, Queued       int32
	Masking                    int32 // ms (Record.Masking)
	// the bytes up and down (Record.UpBytes, DownBytes, ImageFilesSaved),
	// in 32 bits as Masking: 2GiB is past any request a vendor takes
	UpBytes, DownBytes, FilesSaved int32
	// Status and ImageFiles in 16 bits, and Tries in 8, so the row is no
	// larger than its 152 bytes before the counts and upMix were kept:
	// no status passes 32767, no request 32767 images or 255 tries
	// (smallOf, tinyOf)
	Status, ImageFiles int16
	Flags              uint16
	zone               uint16
	Tries              uint8
	// upMix is Record.UpParts, each part's share of UpBytes in 255ths
	// (upMixOf), where Flags has rowUpParts
	upMix [3]uint8
}

// rowZones are the zones rows' times are in, by a row's zone; 0 is the
// zero time. A row held its *time.Location, and that one pointer made
// every []packedRow a slice the collector scans: the pages' and the kept
// buffers' hundreds of thousands of rows, on every cycle, while calls
// came in (#4737). A zone is known by its name and offset, not its
// pointer: a time parsed with an offset, or a chunk read from disk, has
// a new FixedZone each.
var rowZones struct {
	sync.Mutex
	list atomic.Pointer[[]*time.Location]
	ids  map[rowZoneKey]uint16
	seen map[*time.Location]uint16
}

type rowZoneKey struct {
	name   string
	offset int
}

// zoneUTC is UTC's id. time.Local is a zone as any other: a test sets
// it, and a row keeps the zone it was written in.
const zoneUTC = 1

func init() {
	list := []*time.Location{nil, time.UTC}
	rowZones.list.Store(&list)
	rowZones.ids = map[rowZoneKey]uint16{}
	rowZones.seen = map[*time.Location]uint16{}
}

// zoneOf is loc's id in rowZones, added when it is new. Past the most a
// row's zone holds, a new zone's times are kept in UTC: the same
// instants, read in another zone.
func zoneOf(loc *time.Location) uint16 {
	if loc == time.UTC || loc == nil {
		return zoneUTC
	}
	rowZones.Lock()
	defer rowZones.Unlock()
	if id, ok := rowZones.seen[loc]; ok {
		return id
	}
	_, offset := time.Unix(0, 0).In(loc).Zone()
	key := rowZoneKey{loc.String(), offset}
	id, ok := rowZones.ids[key]
	if !ok {
		list := *rowZones.list.Load()
		if len(list) > math.MaxUint16 {
			return zoneUTC
		}
		id = uint16(len(list))
		next := append(list[:len(list):len(list)], loc)
		rowZones.list.Store(&next)
		rowZones.ids[key] = id
	}
	if len(rowZones.seen) >= 1024 { // a pointer each parse: kept bounded
		clear(rowZones.seen)
	}
	rowZones.seen[loc] = id
	return id
}

// msOf is a time in ms as a packedRow keeps it: one past 24 days, which
// no call takes, is kept as the longest it can be.
func msOf(ms int64) int32 { return int32(max(min(ms, math.MaxInt32), math.MinInt32)) }

// tokensOf is a token count as a packedRow keeps it.
func tokensOf(n int64) int32 { return int32(max(min(n, math.MaxInt32), math.MinInt32)) }

// Time is the row's time, in the zone it was written in.
func (p *packedRow) Time() time.Time {
	if p.zone == 0 {
		return time.Time{}
	}
	return time.Unix(0, p.at).In((*rowZones.list.Load())[p.zone])
}

// setTime keeps t as the row's time. The zero time stays zero.
func (p *packedRow) setTime(t time.Time) {
	if t.IsZero() {
		p.at, p.zone = 0, 0
		return
	}
	p.setTimeIn(t, zoneOf(t.Location()))
}

// setTimeIn is setTime of a time in zone, which zoneOf gave.
func (p *packedRow) setTimeIn(t time.Time, zone uint16) {
	if t.IsZero() {
		p.at, p.zone = 0, 0
		return
	}
	p.at, p.zone = t.UnixNano(), zone
}

// rowHandedOn is the Flags bit of Record.HandedOn, rowReasoningHidden
// Record.ReasoningHidden's: 64 is block_price.go's swapKnown, 256
// rowOwnCost
const (
	rowHandedOn        = 128
	rowReasoningHidden = 512
	rowCompactionKnown = 1024
	rowCompaction      = 2048
)

// rowOwnCost marks a call that has its own cost: a reported call that said
// what it cost (#1874), or a media call the gateway costed by what it made
// (tmr11235 on X). Cost is that, which the block pricer keeps, and reading
// the row back gives Record.OwnCost again.
const rowOwnCost = 256

// rowCredits marks a call whose reply said what it cost in its plan's
// credits (#2512): Credits is that, and reading the row back gives
// Record.Credits again.
const rowCredits = 4096

// rowCacheUnknown is the Flags bit of Record.CacheUnknown: its vendor
// counted no cache (#3464).
const rowCacheUnknown = 8192

// rowSocket is the Flags bit of Record.Socket.
const rowSocket = 16384

// rowUpParts marks a row that kept what its bytes up were made of
// (Record.UpParts, packedRow.upMix).
const rowUpParts = 32768

// upMixOf is u's parts as shares of up in 255ths, for a packed row: a
// part rounds to the nearest 255th of the request, so the sums of many
// rows stay within a fraction of a percent.
func upMixOf(u *UpParts, up int) (m [3]uint8) {
	for i, n := range [3]int{u.System, u.Tools, u.Images} {
		m[i] = uint8(min(max((n*255+up/2)/up, 0), 255))
	}
	return m
}

// upPartsOf is what upMixOf kept, as bytes of up.
func upPartsOf(m [3]uint8, up int) *UpParts {
	part := func(i int) int { return up * int(m[i]) / 255 }
	return &UpParts{System: part(0), Tools: part(1), Images: part(2)}
}

type rowChunk struct {
	Archive   []byte
	Locations []*time.Location
	Rows      []packedRow
	Strings   []string
	// Shapes are the rows' strings but rowVaried's, each set kept once:
	// in every row they were 140 of its 328 bytes, and the page holds every
	// row of the period at once. 364k calls had 7300 shapes.
	Shapes   [][rowTexts]uint32
	shapeIDs map[[rowTexts]uint32]uint32
	dict     map[string]uint32
	Bytes    int64
	Count    int
	Latest   time.Time
	mapped   *diskMapping
}

// rowMsg is the Text of a row's Claude message id, after rowText's, and
// rowError its error's
const (
	rowMsg   = 38
	rowError = 9
	// rowClient is the Text of the client's own name, when the user counts
	// it as another agent (Row.Client, #1958)
	rowClient = 33
	// rowTexts is how many strings a row has: rowText's and the message id
	rowTexts = 39
)

// rowVaried are the strings that differ call by call: the error, the
// request and response ids, the archive and the message id. A row keeps
// them itself; every other string is the same for most of a chunk's rows.
var rowVaried = [...]int{rowError, 11, 22, 25, rowMsg}

// rowVariedAt is each Text slot's place in Varied, or -1
var rowVariedAt = func() (at [rowTexts]int8) {
	for i := range at {
		at[i] = -1
	}
	for k, slot := range rowVaried {
		at[slot] = int8(k)
	}
	return at
}()

// text is the string id of p's Text slot
func (c *rowChunk) text(p *packedRow, slot int) uint32 {
	if k := rowVariedAt[slot]; k >= 0 {
		return p.Varied[k]
	}
	return c.Shapes[p.Shape][slot]
}

// texts is every string id of p, by Text slot
func (c *rowChunk) texts(p *packedRow) [rowTexts]uint32 {
	t := c.Shapes[p.Shape]
	for k, slot := range rowVaried {
		t[slot] = p.Varied[k]
	}
	return t
}

// setTexts keeps t, every string id of p by Text slot, in p and Shapes
func (c *rowChunk) setTexts(p *packedRow, t [rowTexts]uint32) {
	for k, slot := range rowVaried {
		p.Varied[k], t[slot] = t[slot], 0
	}
	p.Shape = c.shape(t)
}

// shape is the Shapes entry of t, which is added when there is none
func (c *rowChunk) shape(t [rowTexts]uint32) uint32 {
	if c.shapeIDs == nil {
		c.shapeIDs = make(map[[rowTexts]uint32]uint32, len(c.Shapes))
		for i, s := range c.Shapes {
			c.shapeIDs[s] = uint32(i)
		}
	}
	id, ok := c.shapeIDs[t]
	if !ok {
		id = uint32(len(c.Shapes))
		c.Shapes = append(c.Shapes, t)
		c.shapeIDs[t] = id
		c.Bytes += int64(unsafe.Sizeof(t))
	}
	return id
}

func (c *rowChunk) intern(s string) uint32 {
	if s == "" {
		return 0
	}
	return c.internSlow(s)
}

func (c *rowChunk) internSlow(s string) uint32 {
	if id, ok := c.dict[s]; ok {
		return id
	}
	id := uint32(len(c.Strings))
	c.dict[s] = id
	c.Strings = append(c.Strings, s)
	c.Bytes += int64(len(s) + 48)
	return id
}

func (c *rowChunk) add(r Row, msg string, order int64, failed bool) {
	if c.dict == nil {
		c.dict = map[string]uint32{"": 0}
		c.Strings = []string{""}
	}
	p := packedRow{Tokens: [6]int32{tokensOf(int64(r.Input)), tokensOf(int64(r.Output)), tokensOf(int64(r.CacheRead)), tokensOf(int64(r.CacheWrite)), tokensOf(int64(r.Reasoning)), tokensOf(int64(r.CacheWrite1h))}, Millis: msOf(r.Millis), TTFT: msOf(r.TTFT), FirstText: msOf(r.FirstText), FirstReasoning: msOf(r.FirstReasoning), Sent: msOf(r.Sent), Flow: msOf(r.Flow), Own: msOf(r.Own), Masking: int32(min(r.Masking, math.MaxInt32)), Retried: msOf(r.Retried), Queued: msOf(r.Queued), Order: order, RouteID: r.RouteID, Cost: r.Cost, Status: smallOf(r.Status), Tries: tinyOf(r.Tries), ImageFiles: smallOf(r.ImageFiles), UpBytes: bytesOf(r.UpBytes), DownBytes: bytesOf(r.DownBytes), FilesSaved: bytesOf(r.ImageFilesSaved)}
	p.setTime(r.Time)
	var t [rowTexts]uint32
	t[0] = c.intern(r.Agent)
	t[1] = c.intern(r.Provider)
	t[2] = c.intern(r.Host)
	t[5] = c.intern(r.Model)
	t[6] = c.intern(r.Requested)
	t[7] = c.intern(r.Served)
	t[8] = c.intern(r.Effort)
	t[9] = c.intern(r.Error)
	t[10] = c.intern(r.ErrType)
	t[11] = c.intern(r.RequestID)
	t[12] = c.intern(r.Endpoint)
	t[13] = c.intern(r.Session)
	t[14] = c.intern(r.NativeSession)
	t[15] = c.intern(r.Kind)
	t[16] = c.intern(r.Source)
	t[17] = c.intern(r.Via)
	t[18] = c.intern(r.ProviderKeyID)
	t[19] = c.intern(r.ProviderKeyName)
	t[20] = c.intern(r.CallerKeyID)
	t[21] = c.intern(r.CallerKeyName)
	// Slot 22 is reserved for compatibility with existing usage caches.
	t[23] = c.intern(r.Operation)
	t[24] = c.intern(r.ProviderAccount)
	t[25] = c.intern(r.ResponseID)
	t[26] = c.intern(r.Upstream)
	t[27] = c.intern(r.Subagent)
	t[28] = c.intern(r.ParentAgent)
	t[29] = c.intern(r.Stop)
	t[30] = c.intern(r.TierAsked)
	t[31] = c.intern(r.TierSent)
	t[32] = c.intern(r.TierServed)
	t[33] = c.intern(r.Client)
	t[34] = c.intern(r.CallerIssuerID)
	t[35] = c.intern(r.ClientIP)
	t[36] = c.intern(r.Wire)
	t[37] = c.intern(r.ClientFwd)
	t[rowMsg] = c.intern(msg)
	c.setTexts(&p, t)
	if r.Priced {
		p.Flags |= 1
	}
	if r.Swapped {
		p.Flags |= 2
	}
	if r.Rejected {
		p.Flags |= 4
	}
	if r.ReasoningHidden {
		p.Flags |= rowReasoningHidden
	}
	if r.Routed {
		p.Flags |= 32
	}
	if r.CacheUnknown {
		p.Flags |= rowCacheUnknown
	}
	if r.Socket {
		p.Flags |= rowSocket
	}
	if r.UpParts != nil && p.UpBytes > 0 {
		p.Flags |= rowUpParts
		p.upMix = upMixOf(r.UpParts, int(p.UpBytes))
	}
	if failed {
		p.Flags |= 16
	}
	if r.HandedOn {
		p.Flags |= rowHandedOn
	}
	if r.OwnCost != nil {
		p.Flags |= rowOwnCost
		p.Cost = *r.OwnCost
	}
	if r.Credits != nil {
		p.Flags |= rowCredits
		p.Credits = *r.Credits
	}
	if r.Compaction != nil {
		p.Flags |= rowCompactionKnown
		if *r.Compaction {
			p.Flags |= rowCompaction
		}
	}
	c.Rows = append(c.Rows, p)
	c.Count = len(c.Rows)
	if r.Time.After(c.Latest) {
		c.Latest = r.Time
	}
	c.Bytes += int64(unsafe.Sizeof(packedRow{}))
}

// bytesOf is n in a packed row's 32 bits, held at an int32's ends.
func bytesOf(n int) int32 {
	return int32(max(min(n, math.MaxInt32), math.MinInt32))
}

// smallOf is a count of tries or images in a packed row's 16 bits, one
// past them kept as the most they hold
func smallOf(n int) int16 {
	return int16(max(min(n, math.MaxInt16), 0))
}

// tinyOf is a count of tries in a packed row's 8 bits, as smallOf.
func tinyOf(n int) uint8 {
	return uint8(max(min(n, math.MaxUint8), 0))
}

func (c *rowChunk) row(i int) Row {
	p := &c.Rows[i]
	r := Row{Record: Record{RouteID: p.RouteID, Time: p.Time(), Input: int(p.Tokens[0]), Output: int(p.Tokens[1]), CacheRead: int(p.Tokens[2]), CacheWrite: int(p.Tokens[3]), CacheWrite1h: int(p.Tokens[5]), Reasoning: int(p.Tokens[4]), Millis: int64(p.Millis), TTFT: int64(p.TTFT), FirstText: int64(p.FirstText), FirstReasoning: int64(p.FirstReasoning), ReasoningHidden: p.Flags&rowReasoningHidden != 0, CacheUnknown: p.Flags&rowCacheUnknown != 0, Socket: p.Flags&rowSocket != 0, Sent: int64(p.Sent), Flow: int64(p.Flow), Own: int64(p.Own), Masking: int64(p.Masking), Retried: int64(p.Retried), Queued: int64(p.Queued), Status: int(p.Status), Tries: int(p.Tries), UpBytes: int(p.UpBytes), DownBytes: int(p.DownBytes), ImageFilesSaved: int(p.FilesSaved), ImageFiles: int(p.ImageFiles), HandedOn: p.Flags&rowHandedOn != 0, Rejected: p.Flags&4 != 0}, Cost: p.Cost, Priced: p.Flags&1 != 0, Swapped: p.Flags&2 != 0, Routed: p.Flags&32 != 0}
	if p.Flags&rowCredits != 0 {
		credits := p.Credits
		r.Credits = &credits
	}
	if p.Flags&rowUpParts != 0 && p.UpBytes > 0 {
		r.UpParts = upPartsOf(p.upMix, int(p.UpBytes))
	}
	if p.Flags&rowCompactionKnown != 0 {
		compacted := p.Flags&rowCompaction != 0
		r.Compaction = &compacted
	}
	t := c.texts(p)
	ss := c.Strings
	if id := t[0]; id != 0 {
		r.Agent = ss[id]
	}
	if id := t[1]; id != 0 {
		r.Provider = ss[id]
	}
	if id := t[2]; id != 0 {
		r.Host = ss[id]
	}
	if id := t[5]; id != 0 {
		r.Model = ss[id]
	}
	if id := t[6]; id != 0 {
		r.Requested = ss[id]
	}
	if id := t[7]; id != 0 {
		r.Served = ss[id]
	}
	if id := t[8]; id != 0 {
		r.Effort = ss[id]
	}
	if id := t[9]; id != 0 {
		r.Error = ss[id]
	}
	if id := t[10]; id != 0 {
		r.ErrType = ss[id]
	}
	if id := t[11]; id != 0 {
		r.RequestID = ss[id]
	}
	if id := t[12]; id != 0 {
		r.Endpoint = ss[id]
	}
	if id := t[13]; id != 0 {
		r.Session = ss[id]
	}
	if id := t[14]; id != 0 {
		r.NativeSession = ss[id]
	}
	if id := t[15]; id != 0 {
		r.Kind = ss[id]
	}
	if id := t[16]; id != 0 {
		r.Source = ss[id]
	}
	if id := t[17]; id != 0 {
		r.Via = ss[id]
	}
	if id := t[18]; id != 0 {
		r.ProviderKeyID = ss[id]
	}
	if id := t[19]; id != 0 {
		r.ProviderKeyName = ss[id]
	}
	if id := t[20]; id != 0 {
		r.CallerKeyID = ss[id]
	}
	if id := t[21]; id != 0 {
		r.CallerKeyName = ss[id]
	}
	if id := t[23]; id != 0 {
		r.Operation = ss[id]
	}
	if id := t[24]; id != 0 {
		r.ProviderAccount = ss[id]
	}
	if id := t[25]; id != 0 {
		r.ResponseID = ss[id]
	}
	if id := t[26]; id != 0 {
		r.Upstream = ss[id]
	}
	if id := t[27]; id != 0 {
		r.Subagent = ss[id]
	}
	if id := t[28]; id != 0 {
		r.ParentAgent = ss[id]
	}
	if id := t[29]; id != 0 {
		r.Stop = ss[id]
	}
	if id := t[30]; id != 0 {
		r.TierAsked = ss[id]
	}
	if id := t[31]; id != 0 {
		r.TierSent = ss[id]
	}
	if id := t[32]; id != 0 {
		r.TierServed = ss[id]
	}
	if id := t[33]; id != 0 {
		r.Client = ss[id]
	}
	if id := t[34]; id != 0 {
		r.CallerIssuerID = ss[id]
	}
	if id := t[35]; id != 0 {
		r.ClientIP = ss[id]
	}
	if id := t[36]; id != 0 {
		r.Wire = ss[id]
	}
	if id := t[37]; id != 0 {
		r.ClientFwd = ss[id]
	}
	if r.Swapped && (SameSpelled(r.Model, r.Served) || ServingName(r.Model, r.Served) || RelayRenamed(r.Model, r.Served) || VendorAlias(r.Model, r.Served)) {
		r.Swapped = false // kept before a name spelled otherwise, a vendor's serving name, a relay's rename or the vendor's own alias was the same
	} else if r.Swapped && (RegionTail(r.Model, r.Served) || ListedAs(r.Provider, r.Model, r.Served)) {
		r.Swapped = false // a region's deployment of the model (kept before plugins#628), or the name the provider's list gives the model asked for
	}
	if r.cacheNotCounted() {
		r.CacheUnknown = true // kept before its plugin said its vendor counts no cache
	}
	if r.Source == SourceReported {
		r.Record.Source = SourceReported
	}
	if p.Flags&rowOwnCost != 0 {
		// a reported call's own cost, or a media call's the gateway
		// costed by what it made (tmr11235 on X)
		own := p.Cost
		r.OwnCost = &own
	}
	return r
}

type pageKey struct {
	Period        Period
	Filter        Filter
	Offset, Limit int
	// Date is today in the reader's zone (Filter.Zone): the request
	// state's key turns with this computer's day, and a reader in another
	// zone has a today of their own
	Date string
	// Zone is the zone the page is cut in, Filter.Zone or, for none,
	// Zone(""), which Settings' time zone and day start move: a page
	// asked for with no zone before a change is not served after it
	Zone *time.Location
}
type requestIndex struct {
	sync.Mutex
	key     string
	pages   map[pageKey]RequestPage
	flights map[flightKey]*pageFlight
}

type flightKey struct {
	key string
	q   pageKey
}
type pageFlight struct {
	done chan struct{}
	page RequestPage
}

var requestCache requestIndex

func statKey(path string) string {
	s, e := os.Stat(path)
	if e != nil {
		return path + ":missing"
	}
	return fmt.Sprintf("%s:%d:%d", path, s.Size(), s.ModTime().UnixNano())
}

// liveListKey names a provider's fetched model list by what it holds
// (catalog.LiveKey), not its mtime: the list is saved again, unchanged
// but for its fetch time, on every start and every 45 minutes, and each
// save dropped every chunk and summary built on it. A list that can't be
// read is named by its stat, as before.
func liveListKey(id string) string {
	p := catalog.LivePath(id)
	if k, ok := catalog.LiveKey(id); ok {
		return p + ":" + k
	}
	return statKey(p)
}

func recordHash(path string, n int64) string {
	f, e := os.Open(path)
	if e != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.CopyN(h, f, n); e != nil {
		return ""
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// requestState is what the calls read at now depend on: the gateway log's
// snapshot, the agents' call files, other computers' days, Codex's thread
// identities and what prices and names a call. A change to meta drops the
// request index's chunks; a change to key, its pages. Codex's thread
// identities are in key alone: a chunk's rows don't hold them, the page
// gives them to its rows as it is built, and every new Codex thread, a
// subagent's too, dropped every chunk, so the next page read the whole
// history again (#3493).
type requestState struct {
	snapshot        *logSnapshot
	root, meta, key string
}

func readRequestState(now time.Time) requestState {
	renamed := provider.UsageRenames().Key()
	cfg := settings.Load()
	prices, _ := json.Marshal(cfg.ModelPrices)
	wires, _ := json.Marshal(cfg.Wires())
	meta := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s", renamed, prices, wires, statKey(provider.Path())+provider.KeyRatesKey(), "asked:"+catalogBase(), clientAgentsKey(), clearedKey())
	h := sha256.New()
	for _, current := range provider.All() {
		fmt.Fprintf(h, "%q:%q:%v:%t;", current.ID, current.Where(), current.Catalogs(), current.Key != "")
		fmt.Fprint(h, liveListKey(current.ID))
	}
	meta += fmt.Sprintf("|%x", h.Sum(nil))
	// Group spellings also name chart shares and the model filter. A change
	// must invalidate cells whose filter was judged under the old namespace.
	meta += "|" + provider.UsageNamesKey()
	h.Reset()
	snapshot := readLogSnapshot()
	// a page asked for with no zone is in Zone(""), which Settings' time
	// zone and day start move: kept apart by it, not served from before
	fmt.Fprint(h, meta, snapshot.version, now.In(time.Local).Format("2006-01-02 MST"), "|", Zone("").String())
	return requestState{snapshot: snapshot,
		root: requestRoot(), meta: meta, key: fmt.Sprintf("%x", h.Sum(nil))}
}
func requestRoot() string { return Path() + "|" + catalog.CachePath() }

// ForgetPages releases cached pages when the window goes idle.
func ForgetPages() bool {
	requestCache.Lock()
	defer requestCache.Unlock()
	had := len(requestCache.pages) > 0
	requestCache.pages = nil
	requestCache.key = ""
	return had
}

func QueryPage(p Period, f Filter, offset, limit int) (page RequestPage) {
	if limit <= 0 {
		limit = 100
	}
	limit = min(limit, 500)
	offset = max(0, offset)
	// this computer's zone is one key however it is named: the warm-up and
	// the tray ask with none, the Usage page with time.Local, and each
	// built and kept a page of its own, so the warm-up's warmed nothing the
	// page read and page-v1.json held both (#2278)
	if f.Zone == time.Local {
		f.Zone = nil
	}
	now := Clock().In(f.loc())
	st := readRequestState(now)
	key := st.key
	idx := &requestCache
	idx.Lock()
	if idx.key != key || idx.pages == nil {
		idx.key, idx.pages = key, make(map[pageKey]RequestPage)
	}
	q := pageKey{p, f, offset, limit, now.Format(time.DateOnly), now.Location()}
	if page, ok := idx.pages[q]; ok {
		idx.Unlock()
		return page
	}
	fk := flightKey{key, q}
	if fl := idx.flights[fk]; fl != nil {
		idx.Unlock()
		<-fl.done
		return fl.page
	}
	if idx.flights == nil {
		idx.flights = map[flightKey]*pageFlight{}
	}
	fl := &pageFlight{done: make(chan struct{})}
	idx.flights[fk] = fl
	defer func() {
		requestCache.Lock()
		if requestCache.flights[fk] == fl {
			delete(requestCache.flights, fk)
		}
		requestCache.Unlock()
		fl.page = page
		close(fl.done)
	}()
	idx.Unlock()
	page = pageFromLedgerAt(p, f, offset, limit, LedgerOfAt(p, Filter{}, now), now)
	shared := idx
	shared.Lock()
	defer shared.Unlock()
	if shared.key != key {
		return page
	}
	if len(shared.pages) >= 16 {
		shared.pages = map[pageKey]RequestPage{}
	}
	shared.pages[q] = page
	return page
}

func pageFromLedgerAt(p Period, f Filter, offset, limit int, all Ledgered, now time.Time) RequestPage {
	l := all.Filtered(f)
	out := RequestPage{Sum: l.Sum, Total: len(l.Rows), Agents: l.Agents, Providers: l.Providers, Purposes: []string{}, By: map[string][]Share{}}
	// the same split the streaming path makes, so both pages of the ledger
	// agree: "log" is a call read from an agent's own session file, which
	// the gateway never saw; the rest went through it. Counted with the source
	// pick cleared, as the streaming path does, so the three cells stay
	// switchable whichever one is picked.
	viaFilter := f
	viaFilter.Through = ""
	for _, r := range all.Rows {
		if r.IsRejected() || !viaFilter.keepsRow(&r) {
			continue
		}
		switch r.Source {
		case SourceReported:
			out.Reported.addRow(r)
		default:
			out.Through.addRow(r)
		}
	}
	callers, accounts := map[string]*Group{}, map[[2]string]*Group{}
	purposes := map[string]bool{}
	for i := len(all.Rows) - 1; i >= 0; i-- {
		purposes[PurposeOf(all.Rows[i].Kind)] = true
		var d Totals
		d.addRow(all.Rows[i])
		addCallerRow(callers, &all.Rows[i], &d)
		addAccountRow(accounts, &all.Rows[i], &d)
	}
	// A probe or MCP tool call belongs in the request list, but never
	// contributes a second billable call to totals, charts or speeds.
	rows := l.Rows
	snapshot := readLogSnapshot()
	if len(snapshot.probes) > 0 {
		renames := provider.UsageRenames()
		sites := sync.OnceValue(func() map[string]string { return sitesOf(snapshot.hosts) })
		until := p.Until(now)
		var extra []Row
		providers := make(map[string]bool)
		for _, id := range out.Providers {
			providers[id] = true
		}
		eachProbe(snapshot.probes, p.Since(now), func(r Record, _ int64) {
			if after(until, r.Time) || clearedNow().hides(&r) {
				return
			}
			if r.Source == SourceProbe {
				r.Provider = probeProvider(r, renames, snapshot.hosts, sites)
			} else if r.Provider != "" {
				r.Provider = renames.Of(r.Provider, r.Time)
			}
			if r.Provider != "" {
				providers[r.Provider] = true
			}
			purposes[PurposeOf(r.Kind)] = true
			row := Row{Record: r, Source: r.Source}
			if f.keepsRow(&row) {
				row.Agent, row.Client = reportedAs(r.Agent)
				extra = append(extra, row)
			}
		})
		out.Providers = make([]string, 0, len(providers))
		for id := range providers {
			out.Providers = append(out.Providers, id)
		}
		slices.Sort(out.Providers)
		if len(extra) != 0 {
			slices.Reverse(extra)
			rows = append(slices.Clone(rows), extra...)
			slices.SortStableFunc(rows, func(a, b Row) int { return b.Time.Compare(a.Time) })
		}
	}
	out.Total = len(rows)
	for purpose := range purposes {
		out.Purposes = append(out.Purposes, purpose)
	}
	slices.Sort(out.Purposes)
	out.CallerKeys = callerGroups(callers)
	out.Accounts = callerGroups(accounts)
	offset = min(offset, len(rows))
	out.Rows = slices.Clone(rows[offset:min(len(rows), offset+limit)])
	speeds := speedRank{}
	tools := mcpTally{}
	for _, r := range rows {
		if !r.IsRejected() && !r.IsProbe() {
			speeds.add(&r)
			out.Big.add(&r)
		}
		if f.picksMCP() && r.Kind == KindMCP {
			tools.add(&r)
		}
	}
	if f.picksMCP() {
		out.Tools = tools.list(toolsEnd(p.Until(now), now), f.Day != "")
	}
	out.Speeds, out.ProviderSpeeds = speeds.result(), speeds.providers()
	chartRows := l.Rows
	if f.Day != "" {
		chartFilter := f
		chartFilter.Day = ""
		chartRows = all.Filtered(chartFilter).Rows
		out.ChartBy = map[string][]Share{}
	}
	out.Bucket, out.Series = ledgerSeriesAt(p, chartRows, now)
	if p == heatmapPeriod {
		out.Heat = heatmapOf(p.Since(now), now, func(add func(Row)) {
			for _, r := range chartRows {
				add(r)
			}
		})
	}
	out.AgentModels = map[string][]Share{}
	byAgent := map[string][]Row{}
	for _, r := range all.Filtered(f.Without("modelAt")).Rows {
		a := ReportedAs(r.Agent)
		byAgent[a] = append(byAgent[a], r)
	}
	for a, rows := range byAgent {
		if m := Breakdown(rows, "modelAt"); len(m) > 0 {
			out.AgentModels[a] = m
		}
	}
	for _, d := range Dimensions {
		g := f.Without(d)
		out.By[d] = Breakdown(all.Filtered(g).Rows, d)
		if f.Day != "" {
			g.Day = ""
			out.ChartBy[d] = Breakdown(all.Filtered(g).Rows, d)
		}
	}
	return out
}

// Caller choices cover the period, not just the current page or selected key.
func addCallerRow(groups map[string]*Group, r *Row, d *Totals) {
	if r.CallerKeyID == "" || r.IsRejected() {
		return
	}
	g := groups[r.CallerKeyID]
	if g == nil {
		g = &Group{ID: r.CallerKeyID, CallerKeyID: r.CallerKeyID}
		groups[r.CallerKeyID] = g
	}
	g.CallerKeyName = r.CallerKeyName
	g.plus(d)
}

// Account choices cover the period too: each account that answered a call,
// by provider, for the Account filter, whatever else is picked.
func addAccountRow(groups map[[2]string]*Group, r *Row, d *Totals) {
	who := r.Account()
	if who == "" || r.IsRejected() {
		return
	}
	k := [2]string{r.Provider, who}
	g := groups[k]
	if g == nil {
		g = &Group{ID: r.Provider + "@" + who, Provider: r.Provider, Account: who}
		groups[k] = g
	}
	g.plus(d)
}

func callerGroups[K comparable](groups map[K]*Group) []Group {
	out := make([]Group, 0, len(groups))
	for _, g := range groups {
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b Group) int {
		if a.Tokens() != b.Tokens() {
			return b.Tokens() - a.Tokens()
		}
		if a.Calls != b.Calls {
			return b.Calls - a.Calls
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// chunkRows reads chunks' rows one chunk at a time. A page of the whole
// history held every session file's rows decoded at once, beside the
// packed copies it keeps: ~100 MB of a start that peaked at 508 MB over
// 420k calls. A packed chunk is decoded when a pass reaches it, into a
// buffer the next one's decode reuses, and refs still name the packed
// chunk. Its strings' and shapes' slices are reused the same way.
type chunkRows struct {
	c, open *rowChunk
	// lent: the strings are of the decoded block, not a copy of them, and
	// the next chunk is decoded over them. For a pass that keeps nothing of
	// a row past the next chunk, and clones a string it keeps: the passes
	// that pair a page's calls copied every chunk's strings five times,
	// ~250 MB of a warm start's page (#3493).
	b *rowBuffer
}

// rowBuffer is what a chunkRows decodes into, kept between passes
// (keptRows): each of a page's passes over every chunk grew its own from
// nothing, and a warm start's page and Codex's effort after it allocated
// ~30 MB a pass to read the same rows (#3493).
type rowBuffer struct {
	rows    []packedRow
	strs    []string
	shapes  [][rowTexts]uint32
	decoded []byte
	open    rowChunk
}

// keptRows is the buffers passes put back, kept as matchScratch is. A
// sync.Pool kept them until the next collection, which a poll while an
// agent works runs several times a second, and the next pass grew one to
// the largest session chunk again: ~550 MB of the ~2.7 GB 90 s of polls
// allocated, in matchedBlocks alone (#2278). They go with the matcher's
// scratch, on ReleaseScratch or scratchLinger after the last pass.
var keptRows [4]atomic.Pointer[rowBuffer]

// rowBufferFor is a kept buffer, or a new one when every kept one is out
func rowBufferFor() *rowBuffer {
	for i := range keptRows {
		if b := keptRows[i].Swap(nil); b != nil {
			return b
		}
	}
	return new(rowBuffer)
}

// keepRows puts b back, unless as many are kept as keptRows holds
func keepRows(b *rowBuffer) {
	for i := range keptRows {
		if keptRows[i].CompareAndSwap(nil, b) {
			lingerScratch()
			return
		}
	}
}

// releaseRows lets go of every kept buffer
func releaseRows() {
	for i := range keptRows {
		keptRows[i].Store(nil)
	}
}

// of is c's rows to read. What the page set on c since (a Codex actor or
// compaction, the identities) is read through c.
func (r *chunkRows) of(c *rowChunk) *rowChunk {
	if len(c.Archive) == 0 {
		return c
	}
	if r.c != c {
		if r.b == nil {
			r.b = rowBufferFor()
		}
		b := r.b
		// the block is decoded into b's buffer either way: a pass that
		// copies its strings took one from a sync.Pool, which each
		// collection empties, and grew it again (#4372)
		open := c.unpackReusing(&b.open, b.rows, b.strs, b.shapes, &b.decoded, false)
		if open == nil { // never written so: pack wrote it in this process
			b.open = rowChunk{}
			open = &b.open
		}
		if cap(open.Rows) > cap(b.rows) {
			b.rows = open.Rows[:0]
		}
		if cap(open.Strings) > cap(b.strs) {
			b.strs = open.Strings[:0]
		}
		if cap(open.Shapes) > cap(b.shapes) {
			b.shapes = open.Shapes[:0]
		}
		r.c, r.open = c, open
	}

	return r.open
}

// release hands r's buffers on to the next pass. Nothing r opened is read
// after: a lent string kept from it is a clone, and a row a copy.
func (r *chunkRows) release() {
	if b := r.b; b != nil {
		b.open = rowChunk{}
		clear(b.strs[:cap(b.strs)]) // the strings of a block not lent are its own
		r.b, r.c, r.open = nil, nil, nil
		keepRows(b)
	}
}

// Keep the request log's decode buffers while pages are being polled.
var scratchSweep struct {
	sync.Mutex
	t *time.Timer
}

func lingerScratch() {
	const delay = 30 * time.Second
	scratchSweep.Lock()
	defer scratchSweep.Unlock()
	if scratchSweep.t == nil {
		scratchSweep.t = time.AfterFunc(delay, releaseRows)
	} else {
		scratchSweep.t.Reset(delay)
	}
}
