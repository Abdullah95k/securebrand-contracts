// Package conformance checks that events follow the unified contract's
// rules. Every collector runs it in CI on the events it produces (standard
// G5), and the platform's writer can run it before storing.
//
// It checks what the type system can't: ID formats, registered platform
// codes, envelope completeness, "absent is not zero", estimates marked as
// estimates (owner D-013), comment threading, the media hand-off's deadline
// and consumers, analysis results, erasure requests, and the no-caps rule
// in production.
package conformance

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"
	"gopkg.in/yaml.v3"

	contracts "github.com/abdullah95k/securebrand-contracts"
	analysisv1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/analysis/v1"
	contentv1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/content/v1"
	discoveryv1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/discovery/v1"
	lifecyclev1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/lifecycle/v1"
	mediav1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/media/v1"
	portalv1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/portal/v1"
)

// Registry is the parsed registry/platforms.yaml.
type Registry struct {
	Platforms []struct {
		Code   string `yaml:"code"`
		Status string `yaml:"status"`
	} `yaml:"platforms"`
	EntityKinds     []string            `yaml:"entity_kinds"`
	MessageKinds    map[string][]string `yaml:"message_kinds"`
	MediaOwnerKinds []string            `yaml:"media_owner_kinds"`
	Consumers       []struct {
		Name string `yaml:"name"`
	} `yaml:"consumers"`
}

var (
	regOnce sync.Once
	reg     Registry
	regErr  error
	idRE    = regexp.MustCompile(`^([a-z]{1,4}):([a-z_]+):(.+)$`)
	// Iraq time (Asia/Baghdad), UTC+3 with no daylight saving. A fixed zone,
	// so the check doesn't depend on the host's time-zone data.
	iraq = time.FixedZone("Asia/Baghdad", 3*60*60)
)

// minMediaLifetime is the shortest time a media file is kept (C14).
const minMediaLifetime = 24 * time.Hour

// Load returns the registry embedded in the contract.
func Load() (Registry, error) {
	regOnce.Do(func() { regErr = yaml.Unmarshal(contracts.PlatformsYAML, &reg) })
	return reg, regErr
}

// Problems collects every rule an event breaks.
type Problems []string

func (p *Problems) addf(format string, args ...any) { *p = append(*p, fmt.Sprintf(format, args...)) }

// Err returns nil when there are no problems.
func (p Problems) Err() error {
	if len(p) == 0 {
		return nil
	}
	return fmt.Errorf("contract: %s", strings.Join(p, "; "))
}

// Options change how strict the checks are.
type Options struct {
	// Production forbids test-only values (the CAPPED discovery outcome) and
	// reserved platform codes.
	Production bool
	// Canary allows the CAPPED discovery outcome in production while a
	// collector's canary runs (owner D-012). It changes nothing else.
	Canary bool
}

func (r Registry) platformStatus(code string) string {
	for _, p := range r.Platforms {
		if p.Code == code {
			return p.Status
		}
	}
	return ""
}

// checkID checks "<platform>:<kind>:<native id>" against the registry and
// returns the entity kind.
func checkID(p *Problems, r Registry, field, id, wantPlatform string, opt Options) string {
	m := idRE.FindStringSubmatch(id)
	if m == nil {
		p.addf("%s %q is not <platform>:<kind>:<native id>", field, id)
		return ""
	}
	platform, kind := m[1], m[2]
	switch st := r.platformStatus(platform); {
	case st == "":
		p.addf("%s: platform %q is not in the registry", field, platform)
	case st != "active" && opt.Production:
		p.addf("%s: platform %q is %s, not active", field, platform, st)
	}
	if wantPlatform != "" && platform != wantPlatform {
		p.addf("%s: platform %q differs from the envelope's %q", field, platform, wantPlatform)
	}
	known := false
	for _, k := range r.EntityKinds {
		if k == kind {
			known = true
		}
	}
	if !known {
		p.addf("%s: kind %q is not an entity kind (a subtype belongs in type or subtype)", field, kind)
	}
	return kind
}

// Envelope checks the envelope of a message of the given kind.
func Envelope(env *contentv1.Envelope, messageKind string, opt Options) Problems {
	var p Problems
	r, err := Load()
	if err != nil {
		p.addf("registry: %v", err)
		return p
	}
	if env == nil {
		p.addf("envelope missing")
		return p
	}
	if env.GetEventId() == "" {
		p.addf("envelope.event_id empty")
	}
	if env.GetKind() != messageKind {
		p.addf("envelope.kind %q, want %q", env.GetKind(), messageKind)
	}
	kind := checkID(&p, r, "envelope.id", env.GetId(), env.GetPlatform(), opt)
	if allowed, ok := r.MessageKinds[messageKind]; ok && kind != "" {
		match := false
		for _, k := range allowed {
			if k == kind {
				match = true
			}
		}
		if !match {
			p.addf("envelope.id kind %q not allowed for a %s (want %v)", kind, messageKind, allowed)
		}
	}
	if m := idRE.FindStringSubmatch(env.GetId()); m != nil && env.GetNativeId() != m[3] {
		p.addf("envelope.native_id %q differs from the ID's %q", env.GetNativeId(), m[3])
	}
	if env.GetObservedAt() == nil {
		p.addf("envelope.observed_at missing")
	}
	if env.GetVersion() <= 0 {
		p.addf("envelope.version must be positive")
	}
	pv := env.GetProvenance()
	if pv.GetCollector() == "" {
		p.addf("provenance.collector empty")
	}
	if pv.GetParserVersion() == "" && pv.GetAcquisition() == contentv1.Acquisition_ACQUISITION_SCRAPED_LOGGED_OUT {
		p.addf("provenance.parser_version empty on scraped data")
	}
	return p
}

// checkTime checks a Time's precision, and that an estimate sits at the
// start of its unit (owner D-013): minutes and hours at the start of the
// minute or hour; days, weeks, months and years at 00:00 Iraq time.
func checkTime(p *Problems, field string, t *contentv1.Time) {
	if t == nil || t.GetAt() == nil {
		return
	}
	prec := t.GetPrecision()
	if prec == contentv1.TimePrecision_TIME_PRECISION_UNSPECIFIED {
		p.addf("%s has a time but no precision", field)
		return
	}
	at := t.GetAt().AsTime()
	switch prec {
	case contentv1.TimePrecision_TIME_PRECISION_MINUTE:
		if at.Second() != 0 || at.Nanosecond() != 0 {
			p.addf("%s has minute precision but isn't at the start of a minute (D-013)", field)
		}
	case contentv1.TimePrecision_TIME_PRECISION_HOUR:
		if at.Minute() != 0 || at.Second() != 0 || at.Nanosecond() != 0 {
			p.addf("%s has hour precision but isn't at the start of an hour (D-013)", field)
		}
	case contentv1.TimePrecision_TIME_PRECISION_DAY, contentv1.TimePrecision_TIME_PRECISION_WEEK,
		contentv1.TimePrecision_TIME_PRECISION_MONTH, contentv1.TimePrecision_TIME_PRECISION_YEAR:
		local := at.In(iraq)
		if local.Hour() != 0 || local.Minute() != 0 || local.Second() != 0 || local.Nanosecond() != 0 {
			p.addf("%s has %s precision but isn't 00:00 Iraq time, 21:00 UTC (D-013)", field,
				strings.TrimPrefix(prec.String(), "TIME_PRECISION_"))
		}
	}
}

func checkCount(p *Problems, field string, c *contentv1.Count) {
	if c == nil {
		return
	}
	if c.Hidden && c.Value != nil {
		p.addf("%s is hidden but has a value", field)
	}
	if c.Value != nil && *c.Value < 0 {
		p.addf("%s is negative", field)
	}
	if c.GetExactness() == contentv1.CountExactness_COUNT_EXACTNESS_ROUNDED && c.Value == nil {
		p.addf("%s is rounded but has no value", field)
	}
	if c.Value != nil && c.GetExactness() == contentv1.CountExactness_COUNT_EXACTNESS_UNSPECIFIED {
		p.addf("%s has a value but no exactness: say exact, rounded or lower bound (D-013)", field)
	}
}

func checkEngagement(p *Problems, field string, e *contentv1.Engagement) {
	if e == nil {
		return
	}
	for name, c := range map[string]*contentv1.Count{
		"views": e.Views, "likes": e.Likes, "comments": e.Comments, "replies": e.Replies,
		"shares": e.Shares, "saves": e.Saves, "reposts": e.Reposts, "quotes": e.Quotes,
		"concurrent_viewers": e.ConcurrentViewers,
	} {
		checkCount(p, field+"."+name, c)
	}
	for k, c := range e.Reactions {
		checkCount(p, field+".reactions["+k+"]", c)
	}
	for k, c := range e.Other {
		checkCount(p, field+".other["+k+"]", c)
	}
}

func checkRef(p *Problems, r Registry, field string, a *contentv1.AccountRef, opt Options) {
	if a == nil {
		return
	}
	if a.GetId() == "" && a.GetHandle() == "" && a.GetUrl() == "" && a.GetNativeId() == "" {
		p.addf("%s has no id, native id, handle or url", field)
	}
	if a.GetId() != "" {
		if k := checkID(p, r, field+".id", a.GetId(), "", opt); k != "" && k != "account" {
			p.addf("%s.id kind %q, want account", field, k)
		}
	}
}

// Account checks a content.account.v1 event.
func Account(m *contentv1.Account, opt Options) error {
	p := Envelope(m.GetEnvelope(), "account", opt)
	if !m.GetEnvelope().GetPartial() && m.GetDisplayName() == "" && m.GetHandle() == "" {
		p.addf("account has neither display_name nor handle")
	}
	checkTime(&p, "created_at", m.GetCreatedAt())
	checkTime(&p, "handle_changed_at", m.GetHandleChangedAt())
	checkTime(&p, "name_changed_at", m.GetNameChangedAt())
	return p.Err()
}

// Post checks a content.post.v1 event.
func Post(m *contentv1.Post, opt Options) error {
	r, _ := Load()
	env := m.GetEnvelope()
	p := Envelope(env, "post", opt)
	if id := m.GetAudio().GetAuthorId(); id != "" {
		if k := checkID(&p, r, "audio.author_id", id, env.GetPlatform(), opt); k != "" && k != "account" {
			p.addf("audio.author_id %q: want an account", id)
		}
		if !m.GetAudio().GetOriginal() {
			p.addf("audio.author_id is for an original sound only")
		}
	}
	if k := checkID(&p, r, "account_id", m.GetAccountId(), env.GetPlatform(), opt); k != "" && k != "account" {
		p.addf("account_id kind %q, want account", k)
	}
	if !env.GetPartial() {
		if m.GetType() == contentv1.PostType_POST_TYPE_UNSPECIFIED {
			p.addf("post.type unspecified")
		}
		if m.GetPublishedAt().GetAt() == nil {
			p.addf("post.published_at missing")
		}
	}
	checkTime(&p, "published_at", m.GetPublishedAt())
	checkTime(&p, "video.scheduled_start", m.GetVideo().GetScheduledStart())
	checkTime(&p, "video.live_started_at", m.GetVideo().GetLiveStartedAt())
	checkTime(&p, "video.live_ended_at", m.GetVideo().GetLiveEndedAt())
	checkTime(&p, "flags.edited_at", m.GetFlags().GetEditedAt())
	checkEngagement(&p, "counts", m.GetCounts())
	for i, a := range m.GetMentions() {
		checkRef(&p, r, fmt.Sprintf("mentions[%d]", i), a, opt)
	}
	if a := m.GetAccount(); a != nil {
		checkRef(&p, r, "account", a, opt)
		if a.GetId() != "" && a.GetId() != m.GetAccountId() {
			p.addf("account.id %q differs from account_id %q", a.GetId(), m.GetAccountId())
		}
	}
	checkRef(&p, r, "author", m.GetAuthor(), opt)
	return p.Err()
}

// Comment checks a content.comment.v1 event, including threading.
func Comment(m *contentv1.Comment, opt Options) error {
	r, _ := Load()
	env := m.GetEnvelope()
	p := Envelope(env, "comment", opt)
	if k := checkID(&p, r, "post_id", m.GetPostId(), env.GetPlatform(), opt); k != "" && k != "post" {
		p.addf("post_id kind %q, want post", k)
	}
	switch d := m.GetDepth(); {
	case d < 0:
		p.addf("depth is negative")
	case d == 0 && (m.GetParentCommentId() != "" || m.GetRootCommentId() != ""):
		p.addf("a top-level comment (depth 0) has a parent or root")
	case d > 0 && (m.GetParentCommentId() == "" || m.GetRootCommentId() == ""):
		p.addf("a reply (depth %d) needs both parent_comment_id and root_comment_id", d)
	case d == 1 && m.GetParentCommentId() != m.GetRootCommentId():
		p.addf("a depth-1 reply's parent must be its root")
	}
	if !env.GetPartial() && m.GetPublishedAt().GetAt() == nil {
		p.addf("comment.published_at missing")
	}
	checkTime(&p, "published_at", m.GetPublishedAt())
	checkTime(&p, "flags.edited_at", m.GetFlags().GetEditedAt())
	if a := m.GetAuthor(); a != nil && !a.GetHidden() {
		checkRef(&p, r, "author.account", a.GetAccount(), opt)
	}
	checkEngagement(&p, "counts", m.GetCounts())
	return p.Err()
}

// Metrics checks a content.metrics.v1 event.
func Metrics(m *contentv1.Metrics, opt Options) error {
	p := Envelope(m.GetEnvelope(), "metrics", opt)
	if t := m.GetTargetKind(); t != "post" && t != "comment" {
		p.addf("target_kind %q, want post or comment", t)
	} else if mm := idRE.FindStringSubmatch(m.GetEnvelope().GetId()); mm != nil && mm[2] != t {
		p.addf("envelope.id kind %q differs from target_kind %q", mm[2], t)
	}
	if m.GetCounts() == nil {
		p.addf("metrics without counts")
	}
	checkEngagement(&p, "counts", m.GetCounts())
	return p.Err()
}

// AccountSnapshot checks a content.account_snapshot.v1 event.
func AccountSnapshot(m *contentv1.AccountSnapshot, opt Options) error {
	p := Envelope(m.GetEnvelope(), "account_snapshot", opt)
	if c := m.GetCounts(); c != nil {
		for name, v := range map[string]*contentv1.Count{"followers": c.Followers, "following": c.Following, "posts": c.Posts, "likes": c.Likes, "views": c.Views} {
			checkCount(&p, "counts."+name, v)
		}
	}
	return p.Err()
}

// Media checks a content.media.v1 event.
func Media(m *contentv1.Media, opt Options) error {
	r, _ := Load()
	env := m.GetEnvelope()
	p := Envelope(env, "media", opt)
	checkOwner(&p, r, m.GetOwnerId(), m.GetOwnerKind(), env.GetPlatform(), opt)
	if m.GetType() == contentv1.MediaType_MEDIA_TYPE_UNSPECIFIED {
		p.addf("media.type unspecified")
	}
	return p.Err()
}

// checkOwner checks a media file's owner: a contract ID whose entity kind is
// one media may belong to, and equal to owner_kind.
func checkOwner(p *Problems, r Registry, id, kind, platform string, opt Options) {
	k := checkID(p, r, "owner_id", id, platform, opt)
	if k == "" {
		return
	}
	ok := false
	for _, allowed := range r.MediaOwnerKinds {
		if k == allowed {
			ok = true
		}
	}
	if !ok {
		p.addf("owner_id kind %q can't own media (want one of %v)", k, r.MediaOwnerKinds)
	}
	if kind != "" && kind != k {
		p.addf("owner_kind %q differs from owner_id's kind %q", kind, k)
	}
}

// Playlist checks a content.playlist.v1 event.
func Playlist(m *contentv1.Playlist, opt Options) error {
	r, _ := Load()
	env := m.GetEnvelope()
	p := Envelope(env, "playlist", opt)
	if k := checkID(&p, r, "account_id", m.GetAccountId(), env.GetPlatform(), opt); k != "" && k != "account" {
		p.addf("account_id kind %q, want account", k)
	}
	for i, it := range m.GetItems() {
		if k := checkID(&p, r, fmt.Sprintf("items[%d].post_id", i), it.GetPostId(), env.GetPlatform(), opt); k != "" && k != "post" {
			p.addf("items[%d].post_id kind %q, want post", i, k)
		}
		checkTime(&p, fmt.Sprintf("items[%d].added_at", i), it.GetAddedAt())
	}
	checkCount(&p, "item_count", m.GetItemCount())
	return p.Err()
}

// MediaReady checks a content.media.ready.v1 event.
func MediaReady(m *mediav1.MediaReady, opt Options) error {
	var p Problems
	r, _ := Load()
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if k := checkID(&p, r, "media_id", m.GetMediaId(), m.GetPlatform(), opt); k != "" && k != "media" {
		p.addf("media_id kind %q, want media", k)
	}
	o := m.GetObject()
	if o.GetBucket() == "" || o.GetKey() == "" || o.GetSha256() == "" {
		p.addf("object needs bucket, key and sha256")
	}
	checkOwner(&p, r, m.GetOwnerId(), m.GetOwnerKind(), m.GetPlatform(), opt)
	if m.GetDeleteAfter() == nil {
		p.addf("delete_after missing: every file has a deadline")
	} else if m.GetStoredAt() != nil && m.GetDeleteAfter().AsTime().Sub(m.GetStoredAt().AsTime()) < minMediaLifetime {
		p.addf("delete_after is less than 24 hours after stored_at")
	}
	if len(m.GetRequiredConsumers()) == 0 {
		p.addf("required_consumers empty")
	}
	for _, c := range m.GetRequiredConsumers() {
		if !r.consumer(c) {
			p.addf("required consumer %q is not in the registry's consumers", c)
		}
	}
	if a := m.GetAttempt(); a < 0 || a > 4 {
		p.addf("attempt %d: the first announcement is 1, and a file is announced again at most 3 times", a)
	}
	return p.Err()
}

func (r Registry) consumer(name string) bool {
	for _, c := range r.Consumers {
		if c.Name == name {
			return true
		}
	}
	return false
}

// Candidate checks a discovery.candidate.v1 event.
func Candidate(m *discoveryv1.Candidate, opt Options) error {
	var p Problems
	r, _ := Load()
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	switch st := r.platformStatus(m.GetTargetPlatform()); {
	case st == "":
		p.addf("target_platform %q not in the registry", m.GetTargetPlatform())
	case st != "active" && opt.Production:
		p.addf("target_platform %q is %s", m.GetTargetPlatform(), st)
	}
	checkRef(&p, r, "account", m.GetAccount(), opt)
	if m.GetAccount() == nil {
		p.addf("account missing")
	}
	if m.GetFoundAt() == nil {
		p.addf("found_at missing")
	}
	if m.GetSource() == discoveryv1.Source_SOURCE_UNSPECIFIED {
		p.addf("source unspecified")
	}
	if opt.Production && !opt.Canary && m.GetOutcome() == discoveryv1.Outcome_OUTCOME_CAPPED {
		p.addf("outcome CAPPED is not allowed in production outside a canary (owner D-008, D-012)")
	}
	for i, e := range m.GetEvidence() {
		if e.GetContentTime() != nil {
			checkTime(&p, fmt.Sprintf("evidence[%d].content_time", i), e.GetContentTime())
		}
		if id := e.GetKeywordId(); id != "" && !contracts.ValidKeywordID(id) {
			p.addf("evidence[%d].keyword_id %q is not contracts.KeywordID's form", i, id)
		}
	}
	return p.Err()
}

// ItemAnalysis checks an analysis.result.v1 event.
func ItemAnalysis(m *analysisv1.ItemAnalysis, opt Options) error {
	var p Problems
	r, _ := Load()
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	kind := checkID(&p, r, "content_id", m.GetContentId(), m.GetPlatform(), opt)
	if kind != "" && kind != "post" && kind != "comment" {
		p.addf("content_id kind %q, want post or comment", kind)
	}
	if m.GetKind() != kind {
		p.addf("kind %q differs from content_id's kind %q", m.GetKind(), kind)
	}
	if k := checkID(&p, r, "account_id", m.GetAccountId(), m.GetPlatform(), opt); k != "" && k != "account" {
		p.addf("account_id kind %q, want account", k)
	}
	if kind == "comment" {
		if k := checkID(&p, r, "post_id", m.GetPostId(), m.GetPlatform(), opt); k != "" && k != "post" {
			p.addf("post_id kind %q, want post", k)
		}
		if m.GetDepth() > 0 && m.GetParentCommentId() == "" {
			p.addf("a reply's result needs parent_comment_id")
		}
	}
	if a := m.GetAuthorId(); a != "" {
		if k := checkID(&p, r, "author_id", a, "", opt); k != "" && k != "account" {
			p.addf("author_id kind %q, want account", k)
		}
	}
	if m.GetContentVersion() <= 0 {
		p.addf("content_version must be the analysed item's envelope.version")
	}
	checkMentions(&p, m.GetEntities())
	checkNamed(&p, m.GetNamedEntities())
	checkTopicMatches(&p, "topic_matches", m.GetTopicMatches())
	if r := m.GetReadReason(); !readReasons[r] {
		p.addf("read_reason %q, want post, brand, top, sample or hot", r)
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// MediaProcessed checks a content.media.processed.v1 event: a consumer's
// acknowledgement of one file. Since v1.2.0.
func MediaProcessed(m *mediav1.MediaProcessed, opt Options) error {
	var p Problems
	r, _ := Load()
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if k := checkID(&p, r, "media_id", m.GetMediaId(), m.GetPlatform(), opt); k != "" && k != "media" {
		p.addf("media_id kind %q, want media", k)
	}
	if !r.consumer(m.GetConsumer()) {
		p.addf("consumer %q is not in the registry's consumers", m.GetConsumer())
	}
	switch m.GetStatus() {
	case mediav1.ProcessStatus_PROCESS_STATUS_UNSPECIFIED:
		p.addf("status unspecified")
	case mediav1.ProcessStatus_PROCESS_STATUS_PROCESSED:
	default:
		if m.GetReason() == "" {
			p.addf("a %s acknowledgement needs a reason code", m.GetStatus())
		}
	}
	if m.GetProcessedAt() == nil {
		p.addf("processed_at missing")
	}
	return p.Err()
}

// MediaDeleted checks a content.media.deleted.v1 event. Since v1.2.0.
func MediaDeleted(m *mediav1.MediaDeleted, opt Options) error {
	var p Problems
	r, _ := Load()
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if k := checkID(&p, r, "media_id", m.GetMediaId(), m.GetPlatform(), opt); k != "" && k != "media" {
		p.addf("media_id kind %q, want media", k)
	}
	if m.GetReason() == mediav1.DeleteReason_DELETE_REASON_UNSPECIFIED {
		p.addf("reason unspecified")
	}
	if m.GetDeletedAt() == nil {
		p.addf("deleted_at missing")
	}
	return p.Err()
}

// checkProvenance: who made an analysis result, which version of it, when.
func checkProvenance(p *Problems, pv *analysisv1.Provenance) {
	if pv.GetProducer() == "" || pv.GetAnalysisVersion() == 0 || pv.GetAnalyzedAt() == nil {
		p.addf("provenance needs producer, analysis_version and analyzed_at")
	}
}

// MediaAnalysis checks an analysis.media.v1 event. Since v1.2.0.
func MediaAnalysis(m *analysisv1.MediaAnalysis, opt Options) error {
	var p Problems
	r, _ := Load()
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if k := checkID(&p, r, "media_id", m.GetMediaId(), m.GetPlatform(), opt); k != "" && k != "media" {
		p.addf("media_id kind %q, want media", k)
	}
	checkOwner(&p, r, m.GetOwnerId(), m.GetOwnerKind(), m.GetPlatform(), opt)
	if a := m.GetAccountId(); a != "" {
		if k := checkID(&p, r, "account_id", a, m.GetPlatform(), opt); k != "" && k != "account" {
			p.addf("account_id kind %q, want account", k)
		}
	}
	if m.GetType() == contentv1.MediaType_MEDIA_TYPE_UNSPECIFIED {
		p.addf("type unspecified")
	}
	if m.GetTranscript() != "" && (m.GetTranscriptLang() == "" || m.GetTranscriptSource() == "") {
		p.addf("a transcript needs transcript_lang and transcript_source")
	}
	if a := m.GetAuthorId(); a != "" {
		if k := checkID(&p, r, "author_id", a, "", opt); k != "" && k != "account" {
			p.addf("author_id kind %q, want account", k)
		}
	}
	checkMentions(&p, m.GetEntities())
	checkScreenshot(&p, m.GetScreenshot())
	checkNewsCard(&p, m.GetNewsCard())
	seen := map[string]bool{}
	for i, q := range m.GetQrCodes() {
		checkQR(&p, i, q)
		key := fmt.Sprintf("%d|%s|%s|%s", q.GetKind(), q.GetContent(), q.GetPhone(), q.GetMerchantId())
		if seen[key] {
			p.addf("qr_codes[%d] repeats an earlier code", i)
		}
		seen[key] = true
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// longDigits is a run of digits as long as a phone, card, account or
// transfer number (Western, Arabic and Persian digits, spaces or dashes
// between them): it never belongs in a screenshot's error text.
var longDigits = regexp.MustCompile(`(?:[0-9\x{0660}-\x{0669}\x{06F0}-\x{06F9}][ \-]?){9,}`)

// wholeWifi is the standard text of a Wi-Fi code, which holds the password.
var wholeWifi = regexp.MustCompile(`wifi:[a-z]:`)

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

// maxQuoted is the longest headline and QR text, in characters.
const maxQuoted = 300

func checkConfidence(p *Problems, field string, c float32) {
	if !(c >= 0 && c <= 1) {
		p.addf("%s.confidence %v is outside 0 to 1", field, c)
	}
}

// checkScreenshot: a kind, readable values that can be true, and no
// customer's number. Since v1.14.0.
func checkScreenshot(p *Problems, s *analysisv1.CustomerScreenshot) {
	if s == nil {
		return
	}
	if _, ok := analysisv1.ScreenshotKind_name[int32(s.GetKind())]; !ok || s.GetKind() == 0 {
		p.addf("screenshot.kind %d is unspecified or unknown", s.GetKind())
	}
	for _, v := range []struct {
		name string
		v    *float64
	}{{"download_mbps", s.DownloadMbps}, {"upload_mbps", s.UploadMbps}, {"ping_ms", s.PingMs}, {"amount", s.Amount}} {
		if v.v != nil && (!(*v.v >= 0) || math.IsInf(*v.v, 0)) {
			p.addf("screenshot.%s %v isn't a number of 0 or more", v.name, *v.v)
		}
	}
	if c := s.GetCurrency(); c != "" && (!currencyCode.MatchString(c) || s.Amount == nil) {
		p.addf("screenshot.currency %q: want an ISO 4217 code, and only with an amount", c)
	}
	if longDigits.MatchString(s.GetErrorText()) {
		p.addf("screenshot.error_text holds a long number")
	}
	checkConfidence(p, "screenshot", s.GetConfidence())
}

// checkNewsCard: a kind and the words of the card. Since v1.14.0.
func checkNewsCard(p *Problems, c *analysisv1.NewsCard) {
	if c == nil {
		return
	}
	if _, ok := analysisv1.NewsCardKind_name[int32(c.GetKind())]; !ok || c.GetKind() == 0 {
		p.addf("news_card.kind %d is unspecified or unknown", c.GetKind())
	}
	if n := utf8.RuneCountInString(c.GetHeadline()); n == 0 || n > maxQuoted {
		p.addf("news_card.headline has %d characters, want 1 to %d", n, maxQuoted)
	}
	if c.GetClaimedEntityId() != "" && c.GetClaimedName() == "" {
		p.addf("news_card.claimed_entity_id without the name on the card")
	}
	if d := c.GetPrintedDate(); d != "" {
		if _, err := time.Parse("2006-01-02", d); err != nil {
			p.addf("news_card.printed_date %q isn't YYYY-MM-DD", d)
		}
	}
	checkConfidence(p, "news_card", c.GetConfidence())
}

// checkQR: what each kind needs, and never a password or a login secret.
// Since v1.14.0.
func checkQR(p *Problems, i int, q *analysisv1.QrCode) {
	if _, ok := analysisv1.QrKind_name[int32(q.GetKind())]; !ok || q.GetKind() == 0 {
		p.addf("qr_codes[%d].kind %d is unspecified or unknown", i, q.GetKind())
	}
	low := strings.ToLower(q.GetContent())
	if strings.Contains(low, "otpauth:") || strings.Contains(low, "otpauth-migration:") {
		p.addf("qr_codes[%d].content holds a login secret", i)
	}
	if wholeWifi.MatchString(low) {
		p.addf("qr_codes[%d].content holds a whole Wi-Fi code: only the network's name is kept", i)
	}
	if ph := q.GetPhone(); ph != "" && !e164.MatchString(ph) {
		p.addf("qr_codes[%d].phone isn't E.164", i)
	}
	if q.GetFrameMs() < 0 {
		p.addf("qr_codes[%d].frame_ms is negative", i)
	}
	switch q.GetKind() {
	case analysisv1.QrKind_QR_KIND_LINK:
		if q.GetContent() == "" {
			p.addf("qr_codes[%d]: a link needs content", i)
		}
	case analysisv1.QrKind_QR_KIND_PHONE:
		if q.GetPhone() == "" {
			p.addf("qr_codes[%d]: a phone code needs phone", i)
		}
	case analysisv1.QrKind_QR_KIND_PAYMENT, analysisv1.QrKind_QR_KIND_WIFI, analysisv1.QrKind_QR_KIND_OTHER:
		if q.GetContent() == "" && q.GetMerchantId() == "" && !q.GetContentWithheld() {
			p.addf("qr_codes[%d] is empty", i)
		}
		if utf8.RuneCountInString(q.GetContent()) > maxQuoted {
			p.addf("qr_codes[%d].content is longer than %d characters", i, maxQuoted)
		}
	}
	if q.GetDomain() != "" && q.GetKind() != analysisv1.QrKind_QR_KIND_LINK {
		p.addf("qr_codes[%d].domain without a link", i)
	}
}

var botLevels = map[string]bool{"": true, "suspected": true, "likely": true, "confirmed": true}

// AuthorFlag checks an analysis.author.v1 event. Since v1.2.0.
func AuthorFlag(m *analysisv1.AuthorFlag, opt Options) error {
	var p Problems
	r, _ := Load()
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if k := checkID(&p, r, "author_id", m.GetAuthorId(), m.GetPlatform(), opt); k != "" && k != "account" {
		p.addf("author_id kind %q, want account", k)
	}
	if !botLevels[m.GetBot()] {
		p.addf("bot %q: want empty, suspected, likely or confirmed", m.GetBot())
	}
	if m.GetScore() < 0 {
		p.addf("score %d is negative", m.GetScore())
	}
	if m.GetScoredAt() == nil {
		p.addf("scored_at missing")
	}
	return p.Err()
}

// TopicUpdate checks an analysis.topic.v1 event. Since v1.2.0.
func TopicUpdate(m *analysisv1.TopicUpdate, opt Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	id := m.GetTopicId()
	if id == "" {
		p.addf("topic_id empty")
	}
	if par := m.GetParentId(); par != "" && !strings.HasPrefix(id, par+".") {
		p.addf("topic_id %q doesn't start with its parent %q and a dot", id, par)
	}
	switch m.GetStatus() {
	case "active", "rejected":
		if m.GetMergedInto() != "" {
			p.addf("merged_into is set, but status is %q", m.GetStatus())
		}
	case "merged":
		if m.GetMergedInto() == "" || m.GetMergedInto() == id {
			p.addf("a merged topic needs merged_into, another topic's ID")
		}
	default:
		p.addf("status %q: want active, merged or rejected", m.GetStatus())
	}
	if m.GetTaxonomyVersion() == "" {
		p.addf("taxonomy_version empty")
	}
	if m.GetUpdatedAt() == nil {
		p.addf("updated_at missing")
	}
	return p.Err()
}

// variantLanguages are the languages a keyword variant may carry.
var variantLanguages = map[string]bool{"ar": true, "ar-Latn": true, "ckb": true, "kmr": true, "en": true}

// KeywordVariants checks an analysis.keyword_variants.v1 record (not a
// tombstone). Since v1.3.0.
func KeywordVariants(m *analysisv1.KeywordVariants, opt Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	id := m.GetKeywordId()
	if !contracts.ValidKeywordID(id) {
		p.addf("keyword_id %q is not contracts.KeywordID's form", id)
	} else if want := contracts.KeywordID(m.GetGroup(), m.GetLanguage(), m.GetSpelling()); id != want {
		p.addf("keyword_id %q differs from KeywordID(group, language, spelling) %q", id, want)
	}
	seen := map[string]bool{}
	for i, v := range m.GetVariants() {
		if !variantLanguages[v.GetLanguage()] {
			p.addf("variants[%d].language %q: want ar, ar-Latn, ckb, kmr or en", i, v.GetLanguage())
		}
		if v.GetKind() == analysisv1.VariantKind_VARIANT_KIND_UNSPECIFIED {
			p.addf("variants[%d].kind unspecified", i)
		}
		if !scripts[v.GetScript()] {
			p.addf("variants[%d].script %q: want arabic, latin or empty", i, v.GetScript())
		}
		if c := v.GetConfidence(); c < 0 || c > 1 {
			p.addf("variants[%d].confidence %v outside 0 to 1", i, c)
		}
		if want := contracts.KeywordID(m.GetGroup(), v.GetLanguage(), v.GetSpelling()); v.GetKeywordId() != want {
			p.addf("variants[%d].keyword_id %q differs from KeywordID(group, language, spelling) %q", i, v.GetKeywordId(), want)
		}
		if v.GetKeywordId() == id {
			p.addf("variants[%d] is the keyword itself", i)
		}
		if seen[v.GetKeywordId()] {
			p.addf("variants[%d].keyword_id %q repeated", i, v.GetKeywordId())
		}
		seen[v.GetKeywordId()] = true
	}
	if m.GetInputHash() == "" {
		p.addf("input_hash empty")
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// DiscoveredKeyword checks an analysis.discovered_keywords.v1 record (not a
// tombstone). Since v1.7.0.
func DiscoveredKeyword(m *analysisv1.DiscoveredKeyword, opt Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if m.GetSpelling() == "" {
		p.addf("spelling empty")
	}
	id := m.GetKeywordId()
	if !contracts.ValidKeywordID(id) {
		p.addf("keyword_id %q is not contracts.KeywordID's form", id)
	} else if want := contracts.KeywordID(m.GetGroup(), m.GetLanguage(), m.GetSpelling()); id != want {
		p.addf("keyword_id %q differs from KeywordID(group, language, spelling) %q", id, want)
	}
	if !variantLanguages[m.GetLanguage()] {
		p.addf("language %q: want ar, ar-Latn, ckb, kmr or en", m.GetLanguage())
	}
	if !scripts[m.GetScript()] {
		p.addf("script %q: want arabic, latin or empty", m.GetScript())
	}
	switch src := m.GetSource(); {
	case src == analysisv1.DiscoverySource_DISCOVERY_SOURCE_UNSPECIFIED:
		p.addf("source unspecified")
	case src == analysisv1.DiscoverySource_DISCOVERY_SOURCE_PINNED && !m.GetPinned():
		p.addf("source pinned but pinned is false")
	}
	if sc := m.GetScore(); sc < 0 || sc > 1 {
		p.addf("score %v outside 0 to 1", sc)
	}
	if m.GetPinned() && m.GetExpiresAt() != nil {
		p.addf("a pinned term has no expires_at")
	}
	if !m.GetPinned() && m.GetExpiresAt() == nil {
		p.addf("expires_at missing on a term that isn't pinned")
	}
	if m.GetFirstSeenAt() == nil {
		p.addf("first_seen_at missing")
	}
	if m.GetDecidedAt() == nil {
		p.addf("decided_at missing")
	}
	if m.GetVersion() == 0 {
		p.addf("version 0: start at 1")
	}
	if t := m.GetEvidence().GetTrend(); t < 0 {
		p.addf("evidence.trend %v below 0", t)
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// CandidateScore checks an analysis.candidate_score.v1 event. Since v1.3.0.
func CandidateScore(m *analysisv1.CandidateScore, opt Options) error {
	var p Problems
	r, _ := Load()
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if r.platformStatus(m.GetTargetPlatform()) == "" {
		p.addf("target_platform %q not in the registry", m.GetTargetPlatform())
	}
	if m.GetAccount() == nil {
		p.addf("account missing")
	} else if a := m.GetAccount().GetPlatform(); a != m.GetTargetPlatform() {
		p.addf("account.platform %q differs from target_platform %q", a, m.GetTargetPlatform())
	}
	checkRef(&p, r, "account", m.GetAccount(), opt)
	if m.GetRelevance() == nil {
		p.addf("relevance missing")
	}
	for i, id := range m.GetRelevance().GetMatchedKeywordIds() {
		if !contracts.ValidKeywordID(id) {
			p.addf("relevance.matched_keyword_ids[%d] %q is not contracts.KeywordID's form", i, id)
		}
	}
	if m.GetScoredAt() == nil {
		p.addf("scored_at missing")
	}
	if !bands[m.GetBand()] {
		p.addf("band %q: want high, medium, low or empty", m.GetBand())
	}
	checkTopicMatches(&p, "topic_matches", m.GetTopicMatches())
	for i, in := range m.GetInputs() {
		if !scoreInputs[in] {
			p.addf("inputs[%d] %q: want name, bio, evidence or posts", i, in)
		}
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

var (
	matchedBy   = map[string]bool{"keyword": true, "ai": true, "embedding": true}
	scripts     = map[string]bool{"": true, "arabic": true, "latin": true}
	bands       = map[string]bool{"": true, "high": true, "medium": true, "low": true}
	scoreInputs = map[string]bool{"name": true, "bio": true, "evidence": true, "posts": true}
	readReasons = map[string]bool{"": true, "post": true, "brand": true, "top": true, "sample": true, "hot": true}
)

// checkMentions checks the v1.4.0 match fields of entity mentions: both are
// optional, but a score needs to say how it was found.
func checkMentions(p *Problems, es []*analysisv1.EntityMention) {
	for i, e := range es {
		if b := e.GetMatchedBy(); b != "" && !matchedBy[b] {
			p.addf("entities[%d].matched_by %q: want keyword, ai or embedding", i, b)
		}
		if s := e.GetMatchScore(); s < 0 || s > 1 {
			p.addf("entities[%d].match_score %v outside 0 to 1", i, s)
		} else if s > 0 && e.GetMatchedBy() == "" {
			p.addf("entities[%d] has match_score without matched_by", i)
		}
	}
}

// namedTypes are the kinds of names that ItemAnalysis.named_entities carries.
var namedTypes = map[string]bool{"person_public": true, "organization": true, "media_outlet": true, "brand": true}

func checkNamed(p *Problems, ns []*analysisv1.NamedEntity) {
	for i, n := range ns {
		if n.GetEntityId() == "" {
			p.addf("named_entities[%d].entity_id empty", i)
		}
		if n.GetName() == "" {
			p.addf("named_entities[%d].name empty", i)
		}
		if !namedTypes[n.GetType()] {
			p.addf("named_entities[%d].type %q: want person_public, organization, media_outlet or brand", i, n.GetType())
		}
		if i > 0 && n.GetEntityId() <= ns[i-1].GetEntityId() {
			p.addf("named_entities[%d]: want sorted by entity_id, each once", i)
		}
	}
}

func checkTopicMatches(p *Problems, field string, ts []*analysisv1.TopicMatch) {
	for i, t := range ts {
		if t.GetTopicId() == "" {
			p.addf("%s[%d].topic_id empty", field, i)
		}
		if s := t.GetScore(); s < 0 || s > 1 {
			p.addf("%s[%d].score %v outside 0 to 1", field, i, s)
		}
		if !matchedBy[t.GetMatchedBy()] {
			p.addf("%s[%d].matched_by %q: want keyword, ai or embedding", field, i, t.GetMatchedBy())
		}
	}
}

var (
	personRE = regexp.MustCompile(`^person:[1-9][0-9]*$`)
	sha256RE = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// noHandleSHA256 is the SHA-256 of "fb|handle|" alone. A record with it would
// take the author from every comment whose author has no address name.
const noHandleSHA256 = "524c81e76b873b24c7c253e55cd2e6316c7f54660bb5f15389c763b884888180"

// maxSubjectAliases is the most further IDs one erasure record or answer
// carries: under half of what Kafka takes in one message.
const maxSubjectAliases = 5000

// checkAliases checks the further IDs of an erased Facebook account; subject
// is empty where the record doesn't name it.
func checkAliases(p *Problems, r Registry, ids []string, platform, subject string, opt Options) {
	if len(ids) == 0 {
		return
	}
	if platform != "fb" {
		p.addf("subject_aliases are for an account on fb only")
		return
	}
	if len(ids) > maxSubjectAliases {
		p.addf("%d subject_aliases: at most %d", len(ids), maxSubjectAliases)
		return
	}
	seen := make(map[string]bool, len(ids))
	for i, id := range ids {
		field := fmt.Sprintf("subject_aliases[%d]", i)
		switch {
		case checkID(p, r, field, id, platform, opt) != "account":
			p.addf("%s is not an account", field)
		case strings.Contains(id, ":account:erased:"):
			p.addf("%s is a replacement", field)
		case id == subject:
			p.addf("%s is subject_id itself", field)
		case seen[id]:
			p.addf("%s is there twice", field)
		}
		seen[id] = true
	}
}

// Erasure checks a lifecycle.erasure.v1 record. Since v1.8.0 (D-098).
func Erasure(m *lifecyclev1.Erasure, opt Options) error {
	var p Problems
	r, err := Load()
	if err != nil {
		return err
	}
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if m.GetRequestId() == "" {
		p.addf("request_id empty")
	}
	if !strings.HasPrefix(m.GetOwnerOrderRef(), "D-098/") || len(m.GetOwnerOrderRef()) == len("D-098/") {
		p.addf("owner_order_ref %q: want D-098/<request reference>", m.GetOwnerOrderRef())
	}
	if m.GetRequestedAt() == nil {
		p.addf("requested_at missing")
	}
	if m.GetScope() != lifecyclev1.ErasureScope_ERASURE_SCOPE_PERSONAL_DATA {
		p.addf("scope %s: want personal data", m.GetScope())
	}
	switch m.GetSubjectType() {
	case lifecyclev1.SubjectType_SUBJECT_TYPE_ACCOUNT:
		if checkID(&p, r, "subject_id", m.GetSubjectId(), m.GetPlatform(), opt) != "account" {
			p.addf("subject_id %q is not an account", m.GetSubjectId())
		}
		if strings.Contains(m.GetSubjectId(), ":account:erased:") {
			p.addf("subject_id %q is already a replacement", m.GetSubjectId())
		}
		rep := m.GetReplacementId()
		if checkID(&p, r, "replacement_id", rep, m.GetPlatform(), opt) != "account" ||
			!strings.HasPrefix(rep, m.GetPlatform()+":account:erased:") || len(rep) == len(m.GetPlatform()+":account:erased:") {
			p.addf("replacement_id %q: want %s:account:erased:<random>", rep, m.GetPlatform())
		}
		checkAliases(&p, r, m.GetSubjectAliases(), m.GetPlatform(), m.GetSubjectId(), opt)
		if h := m.GetSubjectHandleSha256(); h != "" && (m.GetPlatform() != "fb" || !sha256RE.MatchString(h)) {
			p.addf("subject_handle_sha256: want 64 lower-case hex digits, for an account on fb only")
		} else if h == noHandleSHA256 {
			p.addf("subject_handle_sha256 is the hash of no name: every author without one has it")
		}
	case lifecyclev1.SubjectType_SUBJECT_TYPE_PERSON:
		if !personRE.MatchString(m.GetSubjectId()) {
			p.addf("subject_id %q: want person:<n>", m.GetSubjectId())
		}
		if m.GetPlatform() != "" || m.GetReplacementId() != "" {
			p.addf("a person has no platform and no replacement_id")
		}
		if len(m.GetSubjectAliases()) > 0 || m.GetSubjectHandleSha256() != "" {
			p.addf("a person has no subject_aliases and no subject_handle_sha256")
		}
	default:
		p.addf("subject_type unspecified")
	}
	return p.Err()
}

// outcomeServices are the services that answer an erasure, and for a
// collector the one platform it answers for.
var outcomeServices = map[string]string{"fbs": "fb", "igs": "ig", "tks": "tt", "yts": "yt", "analysis": "", "writer": ""}

// ErasureOutcome checks a lifecycle.erasure_outcomes.v1 record. Since
// v1.15.0.
func ErasureOutcome(m *lifecyclev1.ErasureOutcome, opt Options) error {
	var p Problems
	r, err := Load()
	if err != nil {
		return err
	}
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if m.GetRequestId() == "" {
		p.addf("request_id empty")
	}
	if strings.Contains(m.GetRequestId(), ":account:") || personRE.MatchString(m.GetRequestId()) {
		p.addf("request_id names a subject: want the request's reference")
	}
	collects, known := outcomeServices[m.GetService()]
	if !known {
		p.addf("service %q: want fbs, igs, tks, yts, analysis or writer", m.GetService())
	}
	switch m.GetSubjectType() {
	case lifecyclev1.SubjectType_SUBJECT_TYPE_ACCOUNT:
		switch st := r.platformStatus(m.GetPlatform()); {
		case st == "":
			p.addf("platform %q is not in the registry", m.GetPlatform())
		case st != "active" && opt.Production:
			p.addf("platform %q is %s, not active", m.GetPlatform(), st)
		}
		if collects != "" && m.GetPlatform() != collects {
			p.addf("%s answers for %s only, not for %q", m.GetService(), collects, m.GetPlatform())
		}
	case lifecyclev1.SubjectType_SUBJECT_TYPE_PERSON:
		if m.GetPlatform() != "" {
			p.addf("a person has no platform")
		}
		if collects != "" {
			p.addf("%s holds no faces: only analysis and writer answer for a person", m.GetService())
		}
	default:
		p.addf("subject_type unspecified")
	}
	refused := m.GetResult() == lifecyclev1.ErasureResult_ERASURE_RESULT_REFUSED
	_, resultKnown := lifecyclev1.ErasureResult_name[int32(m.GetResult())]
	_, reasonKnown := lifecyclev1.ErasureRefusal_name[int32(m.GetReason())]
	switch {
	case !resultKnown:
		p.addf("result %d is not in ErasureResult", m.GetResult())
	case !reasonKnown:
		p.addf("reason %d is not in ErasureRefusal", m.GetReason())
	case m.GetResult() == lifecyclev1.ErasureResult_ERASURE_RESULT_UNSPECIFIED:
		p.addf("result unspecified")
	case refused && m.GetReason() == lifecyclev1.ErasureRefusal_ERASURE_REFUSAL_UNSPECIFIED:
		p.addf("a refusal needs a reason")
	case !refused && m.GetReason() != lifecyclev1.ErasureRefusal_ERASURE_REFUSAL_UNSPECIFIED:
		p.addf("reason is for a refusal only")
	}
	if len(m.GetSubjectAliases()) > 0 {
		if s := m.GetService(); s != "fbs" && s != "writer" {
			p.addf("subject_aliases come from fbs and writer only")
		}
		if refused {
			p.addf("a refusal has no subject_aliases")
		}
		checkAliases(&p, r, m.GetSubjectAliases(), m.GetPlatform(), "", opt)
	}
	if m.GetFinishedAt() == nil {
		p.addf("finished_at missing")
	}
	return p.Err()
}

var (
	faceRE  = regexp.MustCompile(`^face:[1-9][0-9]*$`)
	groupRE = regexp.MustCompile(`^fg:([1-9][0-9]*)$`)
)

// checkLink checks a link's person and who made it (Face and FaceGroup).
func checkLink(p *Problems, field, person, entity string, review analysisv1.LinkReview) {
	if person != "" && !personRE.MatchString(person) {
		p.addf("%s person_id %q: want person:<n>", field, person)
	}
	pending := review == analysisv1.LinkReview_LINK_REVIEW_PENDING || review == analysisv1.LinkReview_LINK_REVIEW_REJECTED
	switch {
	case person == "" && (entity != "" || review != analysisv1.LinkReview_LINK_REVIEW_UNSPECIFIED):
		p.addf("%s: link_entity_id and link_review need a person_id", field)
	case person != "" && review == analysisv1.LinkReview_LINK_REVIEW_UNSPECIFIED:
		p.addf("%s: a person_id needs link_review", field)
	case pending && entity == "":
		p.addf("%s: a pending or rejected link needs link_entity_id", field)
	case review == analysisv1.LinkReview_LINK_REVIEW_CONFIRMED && entity != "":
		p.addf("%s: a confirmed link has no link_entity_id", field)
	}
}

func in01(v float32) bool { return v >= 0 && v <= 1 }

// MediaFaces checks an analysis.media_faces.v1 event. Since v1.9.0.
func MediaFaces(m *analysisv1.MediaFaces, opt Options) error {
	var p Problems
	r, err := Load()
	if err != nil {
		return err
	}
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if k := checkID(&p, r, "media_id", m.GetMediaId(), m.GetPlatform(), opt); k != "" && k != "media" {
		p.addf("media_id kind %q, want media", k)
	}
	checkOwner(&p, r, m.GetOwnerId(), m.GetOwnerKind(), m.GetPlatform(), opt)
	if a := m.GetAccountId(); a != "" {
		if k := checkID(&p, r, "account_id", a, m.GetPlatform(), opt); k != "" && k != "account" {
			p.addf("account_id kind %q, want account", k)
		}
	}
	if m.GetType() == contentv1.MediaType_MEDIA_TYPE_UNSPECIFIED {
		p.addf("type unspecified")
	}
	if m.GetFrames() == 0 {
		p.addf("frames must be at least 1")
	}
	if int(m.GetFacesFound()) < len(m.GetFaces()) {
		p.addf("faces_found %d is less than the %d faces kept", m.GetFacesFound(), len(m.GetFaces()))
	}
	if m.GetDetector() == "" || m.GetEmbedder() == "" {
		p.addf("detector and embedder needed")
	}
	if m.GetVersion() == 0 {
		p.addf("version must be positive")
	}
	seen := map[string]bool{}
	for i, f := range m.GetFaces() {
		field := fmt.Sprintf("faces[%d]", i)
		if !faceRE.MatchString(f.GetFaceId()) {
			p.addf("%s face_id %q: want face:<n>", field, f.GetFaceId())
		} else if seen[f.GetFaceId()] {
			p.addf("%s face_id %q appears twice", field, f.GetFaceId())
		}
		seen[f.GetFaceId()] = true
		if f.GetFrame() >= m.GetFrames() {
			p.addf("%s frame %d: the media has %d frames", field, f.GetFrame(), m.GetFrames())
		}
		if !in01(f.GetLeft()) || !in01(f.GetTop()) || f.GetWidth() <= 0 || f.GetHeight() <= 0 ||
			f.GetLeft()+f.GetWidth() > 1.0001 || f.GetTop()+f.GetHeight() > 1.0001 {
			p.addf("%s: the box must lie within the image (fractions 0 to 1)", field)
		}
		if !in01(f.GetDetectionScore()) || !in01(f.GetQuality()) {
			p.addf("%s: detection_score and quality are 0 to 1", field)
		}
		if !in01(f.GetGroupScore()) {
			p.addf("%s: group_score is 0 to 1", field)
		}
		if !groupRE.MatchString(f.GetGroupId()) {
			p.addf("%s group_id %q: want fg:<N>", field, f.GetGroupId())
		}
		if f.GetMatch() == analysisv1.FaceMatch_FACE_MATCH_UNSPECIFIED {
			p.addf("%s match unspecified", field)
		}
		if f.GetCropKey() == "" {
			p.addf("%s crop_key empty", field)
		}
		checkLink(&p, field, f.GetPersonId(), f.GetLinkEntityId(), f.GetLinkReview())
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// FaceGroup checks an analysis.face_groups.v1 event. Since v1.9.0.
func FaceGroup(m *analysisv1.FaceGroup, opt Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if g := groupRE.FindStringSubmatch(m.GetGroupId()); g == nil {
		p.addf("group_id %q: want fg:<N>", m.GetGroupId())
	} else if g[1] != fmt.Sprint(m.GetNumber()) {
		p.addf("number %d differs from group_id %q", m.GetNumber(), m.GetGroupId())
	}
	switch m.GetState() {
	case analysisv1.FaceGroupState_FACE_GROUP_STATE_UNSPECIFIED:
		p.addf("state unspecified")
	case analysisv1.FaceGroupState_FACE_GROUP_STATE_LINKED:
		if m.GetPersonId() == "" {
			p.addf("a linked group needs person_id")
		}
	case analysisv1.FaceGroupState_FACE_GROUP_STATE_MERGED:
		if !groupRE.MatchString(m.GetMergedInto()) || m.GetMergedInto() == m.GetGroupId() {
			p.addf("a merged group needs merged_into, another fg:<N>")
		}
	}
	if m.GetState() != analysisv1.FaceGroupState_FACE_GROUP_STATE_MERGED && m.GetMergedInto() != "" {
		p.addf("merged_into is only for a merged group")
	}
	if c := m.GetCoverFaceId(); c != "" && !faceRE.MatchString(c) {
		p.addf("cover_face_id %q: want face:<n>", c)
	}
	if m.GetVersion() == 0 {
		p.addf("version must be positive")
	}
	checkLink(&p, "group", m.GetPersonId(), m.GetLinkEntityId(), m.GetLinkReview())
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// Person checks an analysis.persons.v1 event. Since v1.9.0.
func Person(m *analysisv1.Person, opt Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if !personRE.MatchString(m.GetPersonId()) {
		p.addf("person_id %q: want person:<n>", m.GetPersonId())
	}
	if strings.TrimSpace(m.GetName()) == "" {
		p.addf("name empty")
	}
	if m.GetCreatedAt() == nil {
		p.addf("created_at missing")
	}
	if m.GetVersion() == 0 {
		p.addf("version must be positive")
	}
	if m.GetDefinedByEntityId() == StaffEntity {
		p.addf("defined_by_entity_id is for a client entity; empty when our team defined the person")
	}
	if r := m.GetPersonRef(); r != "" && !uuidRE.MatchString(r) {
		p.addf("person_ref %q: want a lowercase UUID", r)
	}
	if t := m.GetMergedInto(); t != "" {
		switch {
		case !personRE.MatchString(t):
			p.addf("merged_into %q: want person:<n>", t)
		case t == m.GetPersonId():
			p.addf("merged_into is the person itself")
		}
		if m.GetWithdrawnAt() == nil {
			p.addf("merged_into needs withdrawn_at")
		}
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

var proposalRE = regexp.MustCompile(`^prop:[1-9][0-9]*$`)

// FaceProposal checks an analysis.face_proposals.v1 record. Since v1.9.0.
func FaceProposal(m *analysisv1.FaceProposal, opt Options) error {
	var p Problems
	r, err := Load()
	if err != nil {
		return err
	}
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if !proposalRE.MatchString(m.GetProposalId()) {
		p.addf("proposal_id %q: want prop:<n>", m.GetProposalId())
	}
	for field, v := range map[string]string{"group_id": m.GetGroupId(), "into_group_id": m.GetIntoGroupId()} {
		if v != "" && !groupRE.MatchString(v) {
			p.addf("%s %q is not fg:<N>", field, v)
		}
	}
	if f := m.GetFaceId(); f != "" && !faceRE.MatchString(f) {
		p.addf("face_id %q is not face:<n>", f)
	}
	if v := m.GetPersonId(); v != "" && !personRE.MatchString(v) {
		p.addf("person_id %q is not person:<n>", v)
	}
	if a := m.GetAccountId(); a != "" && checkID(&p, r, "account_id", a, "", opt) != "account" {
		p.addf("account_id %q is not an account", a)
	}
	if !in01(m.GetScore()) {
		p.addf("score %v outside 0-1", m.GetScore())
	}
	oneTarget := (m.GetFaceId() == "") != (m.GetGroupId() == "")
	switch m.GetKind() {
	case analysisv1.FaceProposalKind_FACE_PROPOSAL_KIND_UNSPECIFIED:
		p.addf("kind unspecified")
	case analysisv1.FaceProposalKind_FACE_PROPOSAL_KIND_MERGE:
		if m.GetGroupId() == "" || m.GetIntoGroupId() == "" || m.GetGroupId() == m.GetIntoGroupId() {
			p.addf("MERGE needs group_id and a different into_group_id")
		}
	case analysisv1.FaceProposalKind_FACE_PROPOSAL_KIND_POSSIBLE_MATCH, analysisv1.FaceProposalKind_FACE_PROPOSAL_KIND_CONFIRM_LINK:
		if !oneTarget || m.GetPersonId() == "" {
			p.addf("%s needs a face or a group, and person_id", m.GetKind())
		}
	case analysisv1.FaceProposalKind_FACE_PROPOSAL_KIND_SEED:
		if m.GetAccountId() == "" {
			p.addf("SEED needs account_id")
		}
	}
	confirm := m.GetKind() == analysisv1.FaceProposalKind_FACE_PROPOSAL_KIND_CONFIRM_LINK
	if e := m.GetLinkEntityId(); confirm == (e == "") || e == StaffEntity {
		p.addf("link_entity_id: a client entity on CONFIRM_LINK, empty otherwise")
	}
	decided := false
	switch m.GetState() {
	case analysisv1.FaceProposalState_FACE_PROPOSAL_STATE_UNSPECIFIED:
		p.addf("state unspecified")
	case analysisv1.FaceProposalState_FACE_PROPOSAL_STATE_ACCEPTED, analysisv1.FaceProposalState_FACE_PROPOSAL_STATE_REJECTED:
		decided = true
	}
	if decided != (m.GetDecidedAt() != nil) {
		p.addf("decided_at is set exactly when accepted or rejected")
	}
	if a := m.GetDecidedByActionId(); a != "" && (!decided || !uuidRE.MatchString(a)) {
		p.addf("decided_by_action_id %q: a face action's UUID, once decided", a)
	}
	if m.GetCreatedAt() == nil {
		p.addf("created_at missing")
	}
	if m.GetVersion() == 0 {
		p.addf("version must be positive")
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// StaffEntity is FaceAction.actor_entity_id for our admin and team.
const StaffEntity = "securebrand"

// MaxMoveFaces is how many faces one MOVE takes (since v1.19.0; one before).
const MaxMoveFaces = 200

// FaceAction checks a portal.face_actions.v1 record. Since v1.9.0.
func FaceAction(m *portalv1.FaceAction, opt Options) error {
	var p Problems
	r, err := Load()
	if err != nil {
		return err
	}
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if !uuidRE.MatchString(m.GetActionId()) {
		p.addf("action_id %q: want a lower-case UUID", m.GetActionId())
	}
	if m.GetOccurredAt() == nil {
		p.addf("occurred_at missing")
	}
	staff := checkActor(&p, m.GetActorUserId(), m.GetActorRole(), m.GetActorEntityId(), m.GetSurface(), m.GetClientBuild())
	for _, f := range m.GetFaceIds() {
		if !faceRE.MatchString(f) {
			p.addf("face_ids: %q is not face:<n>", f)
		}
	}
	for _, g := range m.GetGroupIds() {
		if !groupRE.MatchString(g) {
			p.addf("group_ids: %q is not fg:<N>", g)
		}
	}
	for field, g := range map[string]string{"target_group_id": m.GetTargetGroupId(), "from_group_id": m.GetFromGroupId()} {
		if g != "" && !groupRE.MatchString(g) {
			p.addf("%s %q is not fg:<N>", field, g)
		}
	}
	for field, v := range map[string]string{"person_id": m.GetPersonId(), "target_person_id": m.GetTargetPersonId(), "from_person_id": m.GetFromPersonId()} {
		if v != "" && !personRE.MatchString(v) {
			p.addf("%s %q is not person:<n>", field, v)
		}
	}
	faces, groups := len(m.GetFaceIds()), len(m.GetGroupIds())
	oneFaceOrGroup := (faces == 1) != (groups == 1) && faces+groups == 1
	switch m.GetAction() {
	case portalv1.FaceActionType_FACE_ACTION_TYPE_UNSPECIFIED:
		p.addf("action unspecified")
	case portalv1.FaceActionType_FACE_ACTION_TYPE_LINK, portalv1.FaceActionType_FACE_ACTION_TYPE_UNLINK:
		if !oneFaceOrGroup || m.GetPersonId() == "" {
			p.addf("%s needs one face or one group, and person_id", m.GetAction())
		}
	case portalv1.FaceActionType_FACE_ACTION_TYPE_DEFINE:
		if (faces > 0) == (groups > 0) || groups > 1 {
			p.addf("DEFINE needs faces or one group")
		}
		if !uuidRE.MatchString(m.GetPersonRef()) || strings.TrimSpace(m.GetDisplayName()) == "" {
			p.addf("DEFINE needs person_ref (a UUID) and display_name")
		}
		if a := m.GetSeedAccountId(); a != "" {
			if !staff {
				p.addf("only our admin and team seed from an account")
			}
			if checkID(&p, r, "seed_account_id", a, "", opt) != "account" {
				p.addf("seed_account_id %q is not an account", a)
			}
		}
	case portalv1.FaceActionType_FACE_ACTION_TYPE_MERGE_GROUPS:
		if groups == 0 || m.GetTargetGroupId() == "" {
			p.addf("MERGE_GROUPS needs group_ids and target_group_id")
		}
		for _, g := range m.GetGroupIds() {
			if g == m.GetTargetGroupId() {
				p.addf("MERGE_GROUPS: %s is both a source and the target", g)
			}
		}
	case portalv1.FaceActionType_FACE_ACTION_TYPE_MERGE_PERSONS:
		if !staff {
			p.addf("only our admin and team merge people")
		}
		if m.GetPersonId() == "" || m.GetTargetPersonId() == "" || m.GetPersonId() == m.GetTargetPersonId() {
			p.addf("MERGE_PERSONS needs person_id and a different target_person_id")
		}
	case portalv1.FaceActionType_FACE_ACTION_TYPE_MOVE:
		if faces == 0 || (m.GetFromGroupId() == "") == (m.GetFromPersonId() == "") {
			p.addf("MOVE needs face_ids and one of from_group_id or from_person_id")
		}
		if faces > MaxMoveFaces {
			p.addf("MOVE takes %d faces at most, not %d", MaxMoveFaces, faces)
		}
		seen := make(map[string]bool, faces)
		for _, f := range m.GetFaceIds() {
			if seen[f] {
				p.addf("MOVE names %s twice", f)
			}
			seen[f] = true
		}
		if m.GetTargetGroupId() != "" && m.GetTargetPersonId() != "" {
			p.addf("MOVE takes one target at most")
		}
	case portalv1.FaceActionType_FACE_ACTION_TYPE_NOT_A_FACE:
		if faces == 0 {
			p.addf("NOT_A_FACE needs face_ids")
		}
	case portalv1.FaceActionType_FACE_ACTION_TYPE_ACCEPT, portalv1.FaceActionType_FACE_ACTION_TYPE_REJECT:
		if m.GetProposalId() == "" {
			p.addf("%s needs proposal_id", m.GetAction())
		}
	case portalv1.FaceActionType_FACE_ACTION_TYPE_UNDO:
		if !uuidRE.MatchString(m.GetUndoneActionId()) || m.GetUndoneActionId() == m.GetActionId() {
			p.addf("UNDO needs undone_action_id, another action's UUID")
		}
	}
	return p.Err()
}

var overrideRE = regexp.MustCompile(`^kwo:[1-9][0-9]*$`)

// checkActor checks the who-acted fields FaceAction and KeywordAction share,
// and says whether the actor is our admin or team.
func checkActor(p *Problems, user string, role portalv1.ActorRole, entity, surface, build string) bool {
	if user == "" || strings.Contains(user, "@") {
		p.addf("actor_user_id must be the opaque user ID, never empty or an e-mail address")
	}
	staff := false
	switch role {
	case portalv1.ActorRole_ACTOR_ROLE_UNSPECIFIED:
		p.addf("actor_role unspecified")
	case portalv1.ActorRole_ACTOR_ROLE_STAFF_ADMIN, portalv1.ActorRole_ACTOR_ROLE_STAFF_TEAM:
		staff = true
	}
	if entity == "" || (entity == StaffEntity) != staff {
		p.addf("actor_entity_id %q: %q for our admin and team, the organisation's ID otherwise", entity, StaffEntity)
	}
	if surface != "portal" && surface != "staff_console" {
		p.addf("surface %q: want portal or staff_console", surface)
	}
	if build == "" {
		p.addf("client_build empty")
	}
	return staff
}

// KeywordAction checks a portal.keyword_actions.v1 record. Since v1.10.0.
func KeywordAction(m *portalv1.KeywordAction, opt Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if !uuidRE.MatchString(m.GetActionId()) {
		p.addf("action_id %q: want a lower-case UUID", m.GetActionId())
	}
	if m.GetOccurredAt() == nil {
		p.addf("occurred_at missing")
	}
	staff := checkActor(&p, m.GetActorUserId(), m.GetActorRole(), m.GetActorEntityId(), m.GetSurface(), m.GetClientBuild())
	id, words := m.GetKeywordId(), m.GetSpelling() != ""
	if id != "" && !contracts.ValidKeywordID(id) {
		p.addf("keyword_id %q is not contracts.KeywordID's form", id)
	}
	if l := m.GetLanguage(); l != "" && !variantLanguages[l] {
		p.addf("language %q: want ar, ar-Latn, ckb, kmr or en", l)
	}
	byID := id != "" && !words
	switch m.GetAction() {
	case portalv1.KeywordActionType_KEYWORD_ACTION_TYPE_UNSPECIFIED:
		p.addf("action unspecified")
	case portalv1.KeywordActionType_KEYWORD_ACTION_TYPE_ADD:
		if id != "" || strings.TrimSpace(m.GetSpelling()) == "" || m.GetGroup() == "" || m.GetLanguage() == "" {
			p.addf("ADD needs spelling, group and language, and no keyword_id")
		}
	case portalv1.KeywordActionType_KEYWORD_ACTION_TYPE_PIN, portalv1.KeywordActionType_KEYWORD_ACTION_TYPE_UNPIN,
		portalv1.KeywordActionType_KEYWORD_ACTION_TYPE_REMOVE:
		if !byID {
			p.addf("%s needs keyword_id only", m.GetAction())
		}
	case portalv1.KeywordActionType_KEYWORD_ACTION_TYPE_BLOCK, portalv1.KeywordActionType_KEYWORD_ACTION_TYPE_UNBLOCK:
		if byID == (words && m.GetLanguage() != "") {
			p.addf("%s needs keyword_id, or spelling and language (and group)", m.GetAction())
		}
		if words && m.GetGroup() == "" && !staff {
			p.addf("only our admin and team block or unblock in every group")
		}
	}
	if m.GetEntityId() != "" && m.GetAction() != portalv1.KeywordActionType_KEYWORD_ACTION_TYPE_ADD {
		p.addf("entity_id is for ADD only")
	}
	return p.Err()
}

// KeywordOverride checks an analysis.keyword_overrides.v1 record. Since
// v1.10.0.
func KeywordOverride(m *analysisv1.KeywordOverride, opt Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if !overrideRE.MatchString(m.GetOverrideId()) {
		p.addf("override_id %q: want kwo:<n>", m.GetOverrideId())
	}
	if strings.TrimSpace(m.GetSpelling()) == "" {
		p.addf("spelling empty")
	}
	if !variantLanguages[m.GetLanguage()] {
		p.addf("language %q: want ar, ar-Latn, ckb, kmr or en", m.GetLanguage())
	}
	switch m.GetKind() {
	case analysisv1.KeywordOverrideKind_KEYWORD_OVERRIDE_KIND_UNSPECIFIED:
		p.addf("kind unspecified")
	case analysisv1.KeywordOverrideKind_KEYWORD_OVERRIDE_KIND_PIN:
		if m.GetGroup() == "" {
			p.addf("a pin needs a group")
		}
	}
	if m.GetGroup() == "" {
		if m.GetKeywordId() != "" {
			p.addf("keyword_id must be empty for an every-group block")
		}
	} else if want := contracts.KeywordID(m.GetGroup(), m.GetLanguage(), m.GetSpelling()); m.GetKeywordId() != want {
		p.addf("keyword_id %q differs from KeywordID(group, language, spelling) %q", m.GetKeywordId(), want)
	}
	for field, v := range map[string]string{"set_by_action_id": m.GetSetByActionId(), "lifted_by_action_id": m.GetLiftedByActionId()} {
		if v != "" && !uuidRE.MatchString(v) {
			p.addf("%s %q: want a face or keyword action's UUID", field, v)
		}
	}
	if m.GetLiftedByActionId() != "" && m.GetLiftedAt() == nil {
		p.addf("lifted_by_action_id without lifted_at")
	}
	if m.GetCreatedAt() == nil {
		p.addf("created_at missing")
	}
	if m.GetVersion() == 0 {
		p.addf("version must be positive")
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// Follow checks a content.follow.v1 event. Since v1.12.0.
func Follow(m *contentv1.Follow, opt Options) error {
	r, _ := Load()
	p := Envelope(m.GetEnvelope(), "follow", opt)
	if m.GetDirection() == contentv1.FollowDirection_FOLLOW_DIRECTION_UNSPECIFIED {
		p.addf("direction unspecified")
	}
	if m.GetPerson().GetId() == "" {
		p.addf("person needs an id")
	} else if m.GetPerson().GetId() == m.GetEnvelope().GetId() {
		p.addf("person is the monitored account itself")
	}
	checkRef(&p, r, "person", m.GetPerson(), opt)
	for field, v := range map[string]*int64{"person_posts": m.PersonPosts, "person_followers": m.PersonFollowers, "person_following": m.PersonFollowing} {
		if v != nil && *v < 0 {
			p.addf("%s %d is negative", field, *v)
		}
	}
	return p.Err()
}

var audienceDialects = map[string]bool{"iraqi": true, "gulf": true, "levantine": true, "egyptian": true, "msa": true, "other_arabic": true, "other": true}

var (
	iso639RE      = regexp.MustCompile(`^[a-z]{2,3}$`)
	countryRE     = regexp.MustCompile(`^[A-Z]{2}$`)
	subdivisionRE = regexp.MustCompile(`^[A-Z]{2}-[A-Z0-9]{1,3}$`)
)

// locationStated and locationSupporting sort the signal kinds (D-101).
var (
	locationStated = map[analysisv1.LocationSignalKind]bool{
		analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_STATED_COUNTRY: true, analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_CONTACT_ADDRESS: true,
		analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_BIO: true, analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_NAME: true,
		analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_PHONE_CODE: true, analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_WEB_DOMAIN: true,
		analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_STATED_LOCATION: true,
	}
	locationSupporting = map[analysisv1.LocationSignalKind]bool{
		analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_PLACE_TAGS: true, analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_PLACE_MENTIONS: true,
		analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_DIALECT: true,
	}
)

// checkSubdivision checks an ISO 3166-2 code against its country.
func checkSubdivision(p *Problems, field, sub, country string) {
	if sub == "" {
		return
	}
	if !subdivisionRE.MatchString(sub) {
		p.addf("%s %q: want ISO 3166-2 such as IQ-BG", field, sub)
	} else if sub[:2] != country {
		p.addf("%s %q is not in country %q", field, sub, country)
	}
}

// AccountLocation checks an analysis.account_location.v1 event. Supporting
// signals never place an account alone: a stated basis needs a stated signal
// for the country, an estimated one a network signal. Since v1.12.0.
func AccountLocation(m *analysisv1.AccountLocation, opt Options) error {
	var p Problems
	r, _ := Load()
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if k := checkID(&p, r, "account_id", m.GetAccountId(), m.GetPlatform(), opt); k != "" && k != "account" {
		p.addf("account_id kind %q, want account", k)
	}
	c := m.GetCountryCode()
	stated, network := false, false
	for i, s := range m.GetSignals() {
		f := fmt.Sprintf("signals[%d]", i)
		if s.GetKind() == analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_UNSPECIFIED {
			p.addf("%s kind unspecified", f)
		}
		if !countryRE.MatchString(s.GetCountryCode()) {
			p.addf("%s country_code %q: want ISO 3166-1 alpha-2", f, s.GetCountryCode())
		}
		checkSubdivision(&p, f+".subdivision_code", s.GetSubdivisionCode(), s.GetCountryCode())
		if s.GetCount() < 1 {
			p.addf("%s count must be at least 1", f)
		}
		if w := s.GetWeight(); w < 0 || w > 1 {
			p.addf("%s weight %v: want 0 to 1", f, w)
		}
		if s.GetCountryCode() == c {
			switch {
			case locationStated[s.GetKind()]:
				stated = true
			case !locationSupporting[s.GetKind()]:
				network = true
			}
		}
	}
	switch m.GetBasis() {
	case analysisv1.LocationBasis_LOCATION_BASIS_UNSPECIFIED:
		p.addf("basis unspecified")
	case analysisv1.LocationBasis_LOCATION_BASIS_UNKNOWN:
		if c != "" || m.GetSubdivisionCode() != "" || m.GetCity() != "" {
			p.addf("an unknown basis has no country, subdivision or city")
		}
	default:
		if !countryRE.MatchString(c) {
			p.addf("country_code %q: want ISO 3166-1 alpha-2", c)
		}
		if m.GetBasis() == analysisv1.LocationBasis_LOCATION_BASIS_STATED && !stated {
			p.addf("a stated basis needs a stated signal for %q", c)
		}
		if m.GetBasis() == analysisv1.LocationBasis_LOCATION_BASIS_ESTIMATED {
			for _, s := range m.GetSignals() {
				if locationStated[s.GetKind()] {
					p.addf("an estimated basis has no stated signal: stated decides when present")
					break
				}
			}
			if !network {
				p.addf("an estimated basis needs a network signal for %q: supporting signals never place an account alone", c)
			}
			if m.GetCity() != "" {
				p.addf("city comes only from a stated signal")
			}
		}
	}
	checkSubdivision(&p, "subdivision_code", m.GetSubdivisionCode(), c)
	if v := m.GetConfidence(); v < 0 || v > 1 {
		p.addf("confidence %v: want 0 to 1", v)
	}
	if m.GetComputedAt() == nil {
		p.addf("computed_at missing")
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// AudienceMix checks an analysis.audience_mix.v1 event: shares of at least 5
// commenters each (smaller ones go in "other"), adding up to at most 1.
// Since v1.12.0.
func AudienceMix(m *analysisv1.AudienceMix, opt Options) error {
	var p Problems
	r, _ := Load()
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if k := checkID(&p, r, "account_id", m.GetAccountId(), m.GetPlatform(), opt); k != "" && k != "account" {
		p.addf("account_id kind %q, want account", k)
	}
	if m.GetWindowDays() < 1 || m.GetWindowEnd() == nil {
		p.addf("window_days must be positive and window_end set")
	}
	if m.GetCommenters() < 0 || m.GetCommenters() > m.GetComments() {
		p.addf("commenters %d: want 0 to comments (%d)", m.GetCommenters(), m.GetComments())
	}
	for field, of := range map[string]int64{"commenters_located": m.GetCommentersLocated(), "commenters_with_language": m.GetCommentersWithLanguage()} {
		if of < 0 || of > m.GetCommenters() {
			p.addf("%s %d: want 0 to commenters (%d)", field, of, m.GetCommenters())
		}
	}
	for field, set := range map[string]struct {
		shares []*analysisv1.AudienceShare
		of     int64
	}{"countries": {m.GetCountries(), m.GetCommentersLocated()}, "languages": {m.GetLanguages(), m.GetCommentersWithLanguage()}} {
		var sum float64
		var n int64
		seen := map[string]bool{}
		for i, s := range set.shares {
			f := fmt.Sprintf("%s[%d]", field, i)
			if s.GetValue() == "" || seen[s.GetValue()] {
				p.addf("%s value %q empty or repeated", f, s.GetValue())
			}
			seen[s.GetValue()] = true
			if field == "countries" && s.GetValue() != "other" && !countryRE.MatchString(s.GetValue()) {
				p.addf("%s value %q: want ISO 3166-1 alpha-2 or other", f, s.GetValue())
			}
			if field == "languages" && !audienceDialects[s.GetValue()] && !iso639RE.MatchString(s.GetValue()) {
				p.addf("%s value %q: want iraqi, gulf, levantine, egyptian, msa, other_arabic, an ISO 639 code or other", f, s.GetValue())
			}
			if s.GetValue() != "other" && s.GetCommenters() < 5 {
				p.addf("%s has %d commenters: fewer than 5 go in other", f, s.GetCommenters())
			}
			if v := s.GetShare(); v < 0 || v > 1 {
				p.addf("%s share %v: want 0 to 1", f, v)
			}
			sum += float64(s.GetShare())
			n += s.GetCommenters()
		}
		if sum > 1.001 {
			p.addf("%s shares add up to %.3f, more than 1", field, sum)
		}
		if n > set.of {
			p.addf("%s count %d commenters, more than %d", field, n, set.of)
		}
	}
	if m.GetComputedAt() == nil {
		p.addf("computed_at missing")
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// ClientSources checks a portal.client_sources.v1 record (D-102). Since
// v1.13.0.
func ClientSources(m *portalv1.ClientSources, opt Options) error {
	var p Problems
	r, err := Load()
	if err != nil {
		return err
	}
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if !uuidRE.MatchString(m.GetClientId()) {
		p.addf("client_id %q: want the organisation's lower-case UUID", m.GetClientId())
	}
	if m.GetSentAt() == nil {
		p.addf("sent_at missing")
	}
	if m.GetClosed() && len(m.GetAccounts()) > 0 {
		p.addf("a closed client has no accounts")
	}
	prev := ""
	for i, a := range m.GetAccounts() {
		field := fmt.Sprintf("accounts[%d]", i)
		id := a.GetAccountId()
		if kind := checkID(&p, r, field, id, "", opt); kind != "" && kind != "account" {
			p.addf("%s %q: want <platform>:account:<native id>", field, id)
		}
		if strings.Contains(id, ":account:erased:") {
			p.addf("%s: an erased account's replacement ID is never a source", field)
		}
		if _, ok := portalv1.SourceRole_name[int32(a.GetRole())]; !ok {
			p.addf("%s: role %d is not in SourceRole", field, a.GetRole())
		} else if a.GetRole() == portalv1.SourceRole_SOURCE_ROLE_UNSPECIFIED {
			p.addf("%s: role unspecified", field)
		}
		if i > 0 && id <= prev {
			p.addf("%s: accounts must be sorted, each once (%q after %q)", field, id, prev)
		}
		prev = id
	}
	return p.Err()
}

// The limits of a TrackedNames record.
const (
	maxTrackedNames     = 10_000
	maxTrackedNameChars = 100
	maxTrackedNameBytes = 900_000
)

// TrackedNames checks a portal.tracked_names.v1 record (D-112). A problem
// names a place in the list, never a name: consumers log what this returns.
// Since v1.16.0.
func TrackedNames(m *portalv1.TrackedNames, _ Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if m.GetSentAt() == nil {
		p.addf("sent_at missing")
	}
	if n := len(m.GetNames()); n > maxTrackedNames {
		p.addf("%d names: at most %d", n, maxTrackedNames)
	}
	if n := proto.Size(m); n > maxTrackedNameBytes {
		p.addf("%d bytes: at most %d", n, maxTrackedNameBytes)
	}
	prev := ""
	for i, n := range m.GetNames() {
		text := n.GetText()
		checkTrackedName(&p, fmt.Sprintf("names[%d]", i), text)
		if i > 0 && text <= prev {
			p.addf("names[%d]: names must be sorted, each once", i)
		}
		prev = text
	}
	return p.Err()
}

// checkTrackedName checks one spelling to look for, naming its place only.
func checkTrackedName(p *Problems, place, text string) {
	if _, err := contracts.NameForms(text); err != nil {
		p.addf("%s: %v", place, err)
	}
	switch {
	case strings.TrimSpace(text) != text:
		p.addf("%s: space around the text", place)
	case strings.ContainsFunc(text, unicode.IsControl):
		p.addf("%s: a control character", place)
	}
	if c := utf8.RuneCountInString(text); c > maxTrackedNameChars {
		p.addf("%s: %d characters, at most %d", place, c, maxTrackedNameChars)
	}
}

// brandTypes are the types of EntityMention.type a tracked brand can have.
var brandTypes = map[string]bool{"brand": true, "product": true, "organization": true, "media_outlet": true}

const maxBrandSpellings = 50

// TrackedBrand checks a portal.tracked_brands.v1 record. A problem names a
// place in the record, never a name: consumers log what this returns. Since
// v1.17.0.
func TrackedBrand(m *portalv1.TrackedBrand, _ Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if !uuidRE.MatchString(m.GetBrandRef()) {
		p.addf("brand_ref: want a lower-case UUID")
	}
	if m.GetSentAt() == nil {
		p.addf("sent_at missing")
	}
	if !brandTypes[m.GetType()] {
		p.addf("type: want brand, product, organization or media_outlet")
	}
	checkTrackedName(&p, "name", m.GetName())
	if en := m.GetNameEn(); en != "" {
		checkTrackedName(&p, "name_en", en)
		if en == m.GetName() {
			p.addf("name_en: the name itself, leave it empty")
		}
	}
	if n := len(m.GetSpellings()); n > maxBrandSpellings {
		p.addf("%d spellings: at most %d", n, maxBrandSpellings)
	}
	prev := ""
	for i, s := range m.GetSpellings() {
		checkTrackedName(&p, fmt.Sprintf("spellings[%d]", i), s)
		if s == m.GetName() || s == m.GetNameEn() {
			p.addf("spellings[%d]: the name itself", i)
		}
		if i > 0 && s <= prev {
			p.addf("spellings[%d]: spellings must be sorted, each once", i)
		}
		prev = s
	}
	return p.Err()
}

// TrackedBrandEntity checks an analysis.tracked_brand_entities.v1 record.
// Since v1.17.0.
func TrackedBrandEntity(m *analysisv1.TrackedBrandEntity, _ Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if !uuidRE.MatchString(m.GetBrandRef()) {
		p.addf("brand_ref: want the brand's lower-case UUID")
	}
	if m.GetBrandEventId() == "" {
		p.addf("brand_event_id empty: it names the record answered")
	}
	linked := m.GetState() == analysisv1.TrackedBrandState_TRACKED_BRAND_STATE_LINKED
	refused := m.GetState() == analysisv1.TrackedBrandState_TRACKED_BRAND_STATE_REFUSED
	_, stateKnown := analysisv1.TrackedBrandState_name[int32(m.GetState())]
	_, reasonKnown := analysisv1.TrackedBrandRefusal_name[int32(m.GetReason())]
	switch {
	case !stateKnown:
		p.addf("state %d is not in TrackedBrandState", m.GetState())
	case !reasonKnown:
		p.addf("reason %d is not in TrackedBrandRefusal", m.GetReason())
	case m.GetState() == analysisv1.TrackedBrandState_TRACKED_BRAND_STATE_UNSPECIFIED:
		p.addf("state unspecified")
	case refused != (m.GetReason() != analysisv1.TrackedBrandRefusal_TRACKED_BRAND_REFUSAL_UNSPECIFIED):
		p.addf("reason is set exactly when the brand is refused")
	}
	if linked != (m.GetEntityId() != "") {
		p.addf("entity_id is set exactly when the brand is linked")
	}
	if linked != (m.GetKnownSince() != nil) {
		p.addf("known_since is set exactly when the brand is linked")
	}
	former := map[string]bool{"": true, m.GetEntityId(): true}
	for i, id := range m.GetFormerEntityIds() {
		if !linked || former[id] {
			p.addf("former_entity_ids[%d]: each once, not empty, not entity_id, and only when linked", i)
		}
		former[id] = true
	}
	if m.GetDecidedAt() == nil {
		p.addf("decided_at missing")
	} else if m.GetKnownSince().AsTime().After(m.GetDecidedAt().AsTime()) {
		p.addf("known_since is after decided_at")
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// KeywordActionOutcome checks an analysis.keyword_action_outcomes.v1 record.
// Since v1.17.0.
func KeywordActionOutcome(m *analysisv1.KeywordActionOutcome, _ Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if !uuidRE.MatchString(m.GetActionId()) {
		p.addf("action_id %q: want the action's lower-case UUID", m.GetActionId())
	}
	refused := m.GetResult() == analysisv1.KeywordActionResult_KEYWORD_ACTION_RESULT_REFUSED
	_, resultKnown := analysisv1.KeywordActionResult_name[int32(m.GetResult())]
	_, reasonKnown := analysisv1.KeywordActionRefusal_name[int32(m.GetReason())]
	switch {
	case !resultKnown:
		p.addf("result %d is not in KeywordActionResult", m.GetResult())
	case !reasonKnown:
		p.addf("reason %d is not in KeywordActionRefusal", m.GetReason())
	case m.GetResult() == analysisv1.KeywordActionResult_KEYWORD_ACTION_RESULT_UNSPECIFIED:
		p.addf("result unspecified")
	case refused != (m.GetReason() != analysisv1.KeywordActionRefusal_KEYWORD_ACTION_REFUSAL_UNSPECIFIED):
		p.addf("reason is set exactly when the action is refused")
	}
	if id := m.GetKeywordId(); id != "" && !contracts.ValidKeywordID(id) {
		p.addf("keyword_id: want KeywordID(group, language, spelling)")
	}
	if m.GetDecidedAt() == nil {
		p.addf("decided_at missing")
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// FaceActionOutcome checks an analysis.face_action_outcomes.v1 record. Since
// v1.13.0.
func FaceActionOutcome(m *analysisv1.FaceActionOutcome, opt Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if !uuidRE.MatchString(m.GetActionId()) {
		p.addf("action_id %q: want the action's lower-case UUID", m.GetActionId())
	}
	refused := m.GetResult() == analysisv1.FaceActionResult_FACE_ACTION_RESULT_REFUSED
	_, resultKnown := analysisv1.FaceActionResult_name[int32(m.GetResult())]
	_, reasonKnown := analysisv1.FaceActionRefusal_name[int32(m.GetReason())]
	switch {
	case !resultKnown:
		p.addf("result %d is not in FaceActionResult", m.GetResult())
	case !reasonKnown:
		p.addf("reason %d is not in FaceActionRefusal", m.GetReason())
	case m.GetResult() == analysisv1.FaceActionResult_FACE_ACTION_RESULT_UNSPECIFIED:
		p.addf("result unspecified")
	case refused && m.GetReason() == analysisv1.FaceActionRefusal_FACE_ACTION_REFUSAL_UNSPECIFIED:
		p.addf("a refusal needs a reason")
	case !refused && m.GetReason() != analysisv1.FaceActionRefusal_FACE_ACTION_REFUSAL_UNSPECIFIED:
		p.addf("reason is for a refusal only")
	}
	if g := m.GetGroupId(); g != "" {
		if !groupRE.MatchString(g) {
			p.addf("group_id %q is not fg:<N>", g)
		}
		if refused {
			p.addf("group_id is for an applied action only")
		}
	}
	if m.GetDecidedAt() == nil {
		p.addf("decided_at missing")
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

// ClientSourcesApplied checks an analysis.client_sources_applied.v1 record.
// Since v1.13.0.
func ClientSourcesApplied(m *analysisv1.ClientSourcesApplied, opt Options) error {
	var p Problems
	if m.GetEventId() == "" {
		p.addf("event_id empty")
	}
	if !uuidRE.MatchString(m.GetClientId()) {
		p.addf("client_id %q: want the organisation's lower-case UUID", m.GetClientId())
	}
	state := m.GetState()
	if _, ok := analysisv1.ClientSourcesState_name[int32(state)]; !ok {
		p.addf("state %d is not in ClientSourcesState", state)
	} else if state == analysisv1.ClientSourcesState_CLIENT_SOURCES_STATE_UNSPECIFIED {
		p.addf("state unspecified")
	}
	if m.GetAppliedEventId() == "" {
		if m.GetRejectedEventId() == "" {
			p.addf("applied_event_id or rejected_event_id: one names the record answered")
		}
		if m.GetAccounts() > 0 || m.GetLeftOut() > 0 {
			p.addf("no set is held, so accounts and left_out are 0")
		}
	} else if m.GetRejectedEventId() == m.GetAppliedEventId() {
		p.addf("rejected_event_id is the applied record")
	}
	if state == analysisv1.ClientSourcesState_CLIENT_SOURCES_STATE_CLOSED && m.GetAccounts() > 0 {
		p.addf("a closed client has no accounts")
	}
	if m.GetDecidedAt() == nil {
		p.addf("decided_at missing")
	}
	checkProvenance(&p, m.GetProvenance())
	return p.Err()
}

var modelRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// TextVector checks an analysis.text_vectors.v1 event. Since v1.20.0.
func TextVector(m *analysisv1.TextVector, _ Options) error {
	var p Problems
	if n := len(m.GetTextHash()); n != 16 {
		p.addf("text_hash has %d bytes, want 16", n)
	}
	if m.GetPiece() < 1 || m.GetPiece() > m.GetPieces() {
		p.addf("piece %d of %d: want 1 to pieces", m.GetPiece(), m.GetPieces())
	}
	switch start, end := m.GetCharStart(), m.GetCharEnd(); {
	case m.GetPieces() == 1 && (start != 0 || end != 0):
		p.addf("char_start and char_end are 0 for a whole text")
	case m.GetPieces() > 1 && end <= start:
		p.addf("char_end %d isn't after char_start %d", end, start)
	}
	if !modelRE.MatchString(m.GetModel()) {
		p.addf("model %q: want a short lower-case name", m.GetModel())
	}
	if n := len(m.GetVector()); n == 0 || n != int(m.GetDims()) {
		p.addf("vector has %d values, dims says %d", n, m.GetDims())
	}
	if !slices.ContainsFunc(m.GetVector(), func(b byte) bool { return b != 0 }) {
		p.addf("vector has no direction: every value is 0")
	}
	if m.GetMadeAt() == nil {
		p.addf("made_at missing")
	}
	return p.Err()
}
