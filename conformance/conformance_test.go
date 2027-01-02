package conformance

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	contracts "github.com/abdullah95k/securebrand-contracts"
	analysisv1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/analysis/v1"
	contentv1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/content/v1"
	discoveryv1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/discovery/v1"
	lifecyclev1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/lifecycle/v1"
	mediav1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/media/v1"
	portalv1 "github.com/abdullah95k/securebrand-contracts/gen/go/securebrand/portal/v1"
)

// check maps a sample's file-name prefix to its message type and checker.
var check = map[string]struct {
	new   func() proto.Message
	check func(proto.Message, Options) error
}{
	"post":               {func() proto.Message { return &contentv1.Post{} }, func(m proto.Message, o Options) error { return Post(m.(*contentv1.Post), o) }},
	"comment":            {func() proto.Message { return &contentv1.Comment{} }, func(m proto.Message, o Options) error { return Comment(m.(*contentv1.Comment), o) }},
	"account":            {func() proto.Message { return &contentv1.Account{} }, func(m proto.Message, o Options) error { return Account(m.(*contentv1.Account), o) }},
	"account_snapshot":   {func() proto.Message { return &contentv1.AccountSnapshot{} }, func(m proto.Message, o Options) error { return AccountSnapshot(m.(*contentv1.AccountSnapshot), o) }},
	"metrics":            {func() proto.Message { return &contentv1.Metrics{} }, func(m proto.Message, o Options) error { return Metrics(m.(*contentv1.Metrics), o) }},
	"media":              {func() proto.Message { return &contentv1.Media{} }, func(m proto.Message, o Options) error { return Media(m.(*contentv1.Media), o) }},
	"media_ready":        {func() proto.Message { return &mediav1.MediaReady{} }, func(m proto.Message, o Options) error { return MediaReady(m.(*mediav1.MediaReady), o) }},
	"candidate":          {func() proto.Message { return &discoveryv1.Candidate{} }, func(m proto.Message, o Options) error { return Candidate(m.(*discoveryv1.Candidate), o) }},
	"playlist":           {func() proto.Message { return &contentv1.Playlist{} }, func(m proto.Message, o Options) error { return Playlist(m.(*contentv1.Playlist), o) }},
	"item_analysis":      {func() proto.Message { return &analysisv1.ItemAnalysis{} }, func(m proto.Message, o Options) error { return ItemAnalysis(m.(*analysisv1.ItemAnalysis), o) }},
	"media_processed":    {func() proto.Message { return &mediav1.MediaProcessed{} }, func(m proto.Message, o Options) error { return MediaProcessed(m.(*mediav1.MediaProcessed), o) }},
	"media_deleted":      {func() proto.Message { return &mediav1.MediaDeleted{} }, func(m proto.Message, o Options) error { return MediaDeleted(m.(*mediav1.MediaDeleted), o) }},
	"media_analysis":     {func() proto.Message { return &analysisv1.MediaAnalysis{} }, func(m proto.Message, o Options) error { return MediaAnalysis(m.(*analysisv1.MediaAnalysis), o) }},
	"author_flag":        {func() proto.Message { return &analysisv1.AuthorFlag{} }, func(m proto.Message, o Options) error { return AuthorFlag(m.(*analysisv1.AuthorFlag), o) }},
	"topic_update":       {func() proto.Message { return &analysisv1.TopicUpdate{} }, func(m proto.Message, o Options) error { return TopicUpdate(m.(*analysisv1.TopicUpdate), o) }},
	"keyword_variants":   {func() proto.Message { return &analysisv1.KeywordVariants{} }, func(m proto.Message, o Options) error { return KeywordVariants(m.(*analysisv1.KeywordVariants), o) }},
	"candidate_score":    {func() proto.Message { return &analysisv1.CandidateScore{} }, func(m proto.Message, o Options) error { return CandidateScore(m.(*analysisv1.CandidateScore), o) }},
	"discovered_keyword": {func() proto.Message { return &analysisv1.DiscoveredKeyword{} }, func(m proto.Message, o Options) error { return DiscoveredKeyword(m.(*analysisv1.DiscoveredKeyword), o) }},
	"erasure":            {func() proto.Message { return &lifecyclev1.Erasure{} }, func(m proto.Message, o Options) error { return Erasure(m.(*lifecyclev1.Erasure), o) }},
	"erasure_outcome":    {func() proto.Message { return &lifecyclev1.ErasureOutcome{} }, func(m proto.Message, o Options) error { return ErasureOutcome(m.(*lifecyclev1.ErasureOutcome), o) }},
	"media_faces":        {func() proto.Message { return &analysisv1.MediaFaces{} }, func(m proto.Message, o Options) error { return MediaFaces(m.(*analysisv1.MediaFaces), o) }},
	"face_group":         {func() proto.Message { return &analysisv1.FaceGroup{} }, func(m proto.Message, o Options) error { return FaceGroup(m.(*analysisv1.FaceGroup), o) }},
	"person":             {func() proto.Message { return &analysisv1.Person{} }, func(m proto.Message, o Options) error { return Person(m.(*analysisv1.Person), o) }},
	"face_proposal":      {func() proto.Message { return &analysisv1.FaceProposal{} }, func(m proto.Message, o Options) error { return FaceProposal(m.(*analysisv1.FaceProposal), o) }},
	"keyword_action":     {func() proto.Message { return &portalv1.KeywordAction{} }, func(m proto.Message, o Options) error { return KeywordAction(m.(*portalv1.KeywordAction), o) }},
	"keyword_override":   {func() proto.Message { return &analysisv1.KeywordOverride{} }, func(m proto.Message, o Options) error { return KeywordOverride(m.(*analysisv1.KeywordOverride), o) }},
	"face_action":        {func() proto.Message { return &portalv1.FaceAction{} }, func(m proto.Message, o Options) error { return FaceAction(m.(*portalv1.FaceAction), o) }},
	"follow":             {func() proto.Message { return &contentv1.Follow{} }, func(m proto.Message, o Options) error { return Follow(m.(*contentv1.Follow), o) }},
	"account_location":   {func() proto.Message { return &analysisv1.AccountLocation{} }, func(m proto.Message, o Options) error { return AccountLocation(m.(*analysisv1.AccountLocation), o) }},
	"audience_mix":       {func() proto.Message { return &analysisv1.AudienceMix{} }, func(m proto.Message, o Options) error { return AudienceMix(m.(*analysisv1.AudienceMix), o) }},
	"client_sources":     {func() proto.Message { return &portalv1.ClientSources{} }, func(m proto.Message, o Options) error { return ClientSources(m.(*portalv1.ClientSources), o) }},
	"tracked_names":      {func() proto.Message { return &portalv1.TrackedNames{} }, func(m proto.Message, o Options) error { return TrackedNames(m.(*portalv1.TrackedNames), o) }},
	"client_sources_applied": {func() proto.Message { return &analysisv1.ClientSourcesApplied{} }, func(m proto.Message, o Options) error {
		return ClientSourcesApplied(m.(*analysisv1.ClientSourcesApplied), o)
	}},
	"tracked_brand": {func() proto.Message { return &portalv1.TrackedBrand{} }, func(m proto.Message, o Options) error { return TrackedBrand(m.(*portalv1.TrackedBrand), o) }},
	"tracked_brand_entity": {func() proto.Message { return &analysisv1.TrackedBrandEntity{} }, func(m proto.Message, o Options) error {
		return TrackedBrandEntity(m.(*analysisv1.TrackedBrandEntity), o)
	}},
	"keyword_action_outcome": {func() proto.Message { return &analysisv1.KeywordActionOutcome{} }, func(m proto.Message, o Options) error {
		return KeywordActionOutcome(m.(*analysisv1.KeywordActionOutcome), o)
	}},
	"text_vector":         {func() proto.Message { return &analysisv1.TextVector{} }, func(m proto.Message, o Options) error { return TextVector(m.(*analysisv1.TextVector), o) }},
	"face_action_outcome": {func() proto.Message { return &analysisv1.FaceActionOutcome{} }, func(m proto.Message, o Options) error { return FaceActionOutcome(m.(*analysisv1.FaceActionOutcome), o) }},
}

func load(t *testing.T, path string) (proto.Message, func(proto.Message, Options) error) {
	t.Helper()
	prefix := strings.SplitN(filepath.Base(path), ".", 2)[0]
	c, ok := check[prefix]
	if !ok {
		t.Fatalf("%s: no checker for prefix %q", path, prefix)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := c.new()
	// Unknown fields are an error: a sample must use only contract fields.
	if err := (protojson.UnmarshalOptions{}).Unmarshal(b, m); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return m, c.check
}

// Every sample parses into its type and passes the production checks.
func TestSamplesConform(t *testing.T) {
	files, err := filepath.Glob("../samples/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no samples: %v", err)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			m, fn := load(t, f)
			if err := fn(m, Options{Production: true}); err != nil {
				t.Errorf("%v", err)
			}
		})
	}
}

// Each broken variant of a sample must be rejected.
func TestRulesCatchMistakes(t *testing.T) {
	cases := []struct {
		name, sample, want string
		mutate             func(proto.Message)
	}{
		{"subtype in the ID", "post.tt.json", "not an entity kind", func(m proto.Message) {
			m.(*contentv1.Post).Envelope.Id = "tt:reel:7400000000000000001"
		}},
		{"unregistered platform", "post.tt.json", "not in the registry", func(m proto.Message) {
			p := m.(*contentv1.Post)
			p.Envelope.Platform, p.Envelope.Id, p.AccountId = "zz", "zz:post:1", "zz:account:1"
		}},
		{"reserved platform in production", "post.tt.json", "reserved, not active", func(m proto.Message) {
			p := m.(*contentv1.Post)
			p.Envelope.Platform, p.Envelope.Id, p.AccountId = "x", "x:post:7400000000000000001", "x:account:1"
		}},
		{"time without precision", "post.tt.json", "no precision", func(m proto.Message) {
			m.(*contentv1.Post).PublishedAt.Precision = contentv1.TimePrecision_TIME_PRECISION_UNSPECIFIED
		}},
		{"hidden count with a value", "post.tt.json", "hidden but has a value", func(m proto.Message) {
			m.(*contentv1.Post).Counts.Likes.Hidden = true
		}},
		{"zero version", "post.tt.json", "version must be positive", func(m proto.Message) {
			m.(*contentv1.Post).Envelope.Version = 0
		}},
		{"reply without root", "comment.yt.json", "needs both", func(m proto.Message) {
			m.(*contentv1.Comment).RootCommentId = ""
		}},
		{"top-level comment with a parent", "comment.fb.deleted.json", "has a parent or root", func(m proto.Message) {
			m.(*contentv1.Comment).ParentCommentId = "fb:comment:1"
		}},
		{"metrics kind mismatch", "metrics.fb.json", "differs from target_kind", func(m proto.Message) {
			m.(*contentv1.Metrics).TargetKind = "comment"
		}},
		{"media without a deadline", "media_ready.tt.json", "delete_after missing", func(m proto.Message) {
			m.(*mediav1.MediaReady).DeleteAfter = nil
		}},
		{"discovery cap in production", "candidate.yt-to-fb.json", "not allowed in production", func(m proto.Message) {
			m.(*discoveryv1.Candidate).Outcome = discoveryv1.Outcome_OUTCOME_CAPPED
		}},
		{"day estimate not at Iraq midnight", "comment.yt.json", "isn't 00:00 Iraq time", func(m proto.Message) {
			m.(*contentv1.Comment).PublishedAt.At = timestamppb.New(time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
		}},
		{"acknowledgement by an unknown consumer", "media_processed.tt.json", "not in the registry's consumers", func(m proto.Message) {
			m.(*mediav1.MediaProcessed).Consumer = "someone-else"
		}},
		{"skipped without a reason", "media_processed.tt.json", "needs a reason code", func(m proto.Message) {
			x := m.(*mediav1.MediaProcessed)
			x.Status = mediav1.ProcessStatus_PROCESS_STATUS_SKIPPED
			x.Reason = ""
		}},
		{"deletion without a reason", "media_deleted.tt.json", "reason unspecified", func(m proto.Message) {
			m.(*mediav1.MediaDeleted).Reason = mediav1.DeleteReason_DELETE_REASON_UNSPECIFIED
		}},
		{"media analysis of a comment-owned file mislabelled", "media_analysis.tt.json", "differs from owner_id's kind", func(m proto.Message) {
			m.(*analysisv1.MediaAnalysis).OwnerKind = "comment"
		}},
		{"media analysis without provenance", "media_analysis.tt.json", "provenance needs", func(m proto.Message) {
			m.(*analysisv1.MediaAnalysis).Provenance = nil
		}},
		{"transcript without its language", "media_analysis.tt.json", "transcript needs", func(m proto.Message) {
			m.(*analysisv1.MediaAnalysis).TranscriptLang = ""
		}},
		{"screenshot without a kind", "media_analysis.tt.json", "screenshot.kind", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.Screenshot.Kind = 0
		}},
		{"screenshot kind outside the enum", "media_analysis.tt.json", "screenshot.kind", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.Screenshot.Kind = 99
		}},
		{"negative speed", "media_analysis.tt.json", "download_mbps", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.Screenshot.DownloadMbps = proto.Float64(-1)
		}},
		{"speed that is not a number", "media_analysis.tt.json", "upload_mbps", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.Screenshot.UploadMbps = proto.Float64(math.NaN())
		}},
		{"currency without an amount", "media_analysis.tt.json", "screenshot.currency", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.Screenshot.Currency = "IQD"
		}},
		{"card number in the error text", "media_analysis.tt.json", "long number", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.Screenshot.ErrorText = "declined 4000 1234 5678 9010"
		}},
		{"phone number in Arabic digits in the error text", "media_analysis.tt.json", "long number", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.Screenshot.ErrorText = "اتصل ٠٧٧٠١٢٣٤٥٦٧"
		}},
		{"screenshot confidence over 1", "media_analysis.tt.json", "screenshot.confidence", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.Screenshot.Confidence = 1.2
		}},
		{"news card without a kind", "media_analysis.tt.json", "news_card.kind", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.NewsCard.Kind = 0
		}},
		{"news card without its words", "media_analysis.tt.json", "news_card.headline", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.NewsCard.Headline = ""
		}},
		{"news card with a partial date", "media_analysis.tt.json", "printed_date", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.NewsCard.PrintedDate = "2026-11"
		}},
		{"linked outlet without its name", "media_analysis.tt.json", "without the name on the card", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.NewsCard.ClaimedEntityId, x.NewsCard.ClaimedName = "ent-fake-brand", ""
		}},
		{"login secret in a QR code", "media_analysis.tt.json", "login secret", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.QrCodes[0].Content = "otpauth://totp/demo?secret=ABC"
		}},
		{"whole Wi-Fi code kept", "media_analysis.tt.json", "whole Wi-Fi code", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.QrCodes[1].Content = "WIFI:S:Cafe-Demo;T:WPA;P:demo;;"
		}},
		{"phone not in E.164", "media_analysis.tt.json", "E.164", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.QrCodes[0].Phone = "07701234567"
		}},
		{"phone code without a number", "media_analysis.tt.json", "needs phone", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.QrCodes[0].Kind, x.QrCodes[0].Domain = analysisv1.QrKind_QR_KIND_PHONE, ""
		}},
		{"empty QR code", "media_analysis.tt.json", "is empty", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.QrCodes[1].Content, x.QrCodes[1].ContentWithheld = "", false
		}},
		{"the same QR code twice", "media_analysis.tt.json", "repeats an earlier code", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.QrCodes = append(x.QrCodes, x.QrCodes[0])
		}},
		{"domain on a code that is no link", "media_analysis.tt.json", "without a link", func(m proto.Message) {
			x := m.(*analysisv1.MediaAnalysis)
			x.QrCodes[1].Domain = "example.com"
		}},
		{"unknown bot level", "author_flag.tt.json", "want empty, suspected", func(m proto.Message) {
			m.(*analysisv1.AuthorFlag).Bot = "maybe"
		}},
		{"author flag on a post ID", "author_flag.tt.json", "want account", func(m proto.Message) {
			m.(*analysisv1.AuthorFlag).AuthorId = "tt:post:7400000000000000001"
		}},
		{"sub-topic outside its parent", "topic_update.json", "doesn't start with its parent", func(m proto.Message) {
			m.(*analysisv1.TopicUpdate).ParentId = "services.banking"
		}},
		{"merged topic without a target", "topic_update.json", "needs merged_into", func(m proto.Message) {
			x := m.(*analysisv1.TopicUpdate)
			x.Status = "merged"
			x.MergedInto = ""
		}},
		{"variant ID not made from its spelling", "keyword_variants.json", "differs from KeywordID", func(m proto.Message) {
			m.(*analysisv1.KeywordVariants).Variants[0].Spelling = "كهرباء"
		}},
		{"variant without a kind", "keyword_variants.json", "kind unspecified", func(m proto.Message) {
			m.(*analysisv1.KeywordVariants).Variants[1].Kind = analysisv1.VariantKind_VARIANT_KIND_UNSPECIFIED
		}},
		{"variant in an unknown language", "keyword_variants.json", "want ar, ar-Latn", func(m proto.Message) {
			v := m.(*analysisv1.KeywordVariants).Variants[0]
			v.Language, v.KeywordId = "fr", "electricity:fr:الکهربا"
		}},
		{"keyword ID not its spelling's", "keyword_variants.json", "differs from KeywordID(group, language, spelling)", func(m proto.Message) {
			m.(*analysisv1.KeywordVariants).Group = "power"
		}},
		{"score for another platform's account", "candidate_score.fb.json", "differs from target_platform", func(m proto.Message) {
			m.(*analysisv1.CandidateScore).TargetPlatform = "ig"
		}},
		{"score without relevance", "candidate_score.fb.json", "relevance missing", func(m proto.Message) {
			m.(*analysisv1.CandidateScore).Relevance = nil
		}},
		{"score without provenance", "candidate_score.fb.json", "provenance needs", func(m proto.Message) {
			m.(*analysisv1.CandidateScore).Provenance = nil
		}},
		{"unknown band", "candidate_score.fb.json", "want high, medium, low", func(m proto.Message) {
			m.(*analysisv1.CandidateScore).Band = "top"
		}},
		{"topic match without its method", "candidate_score.fb.json", "matched_by \"\"", func(m proto.Message) {
			m.(*analysisv1.CandidateScore).TopicMatches[0].MatchedBy = ""
		}},
		{"unknown score input", "candidate_score.fb.json", "want name, bio", func(m proto.Message) {
			x := m.(*analysisv1.CandidateScore)
			x.Inputs = append(x.Inputs, "phone")
		}},
		{"topic match score above 1", "item_analysis.fb.json", "outside 0 to 1", func(m proto.Message) {
			m.(*analysisv1.ItemAnalysis).TopicMatches[0].Score = 1.5
		}},
		{"mention score without its method", "item_analysis.fb.json", "without matched_by", func(m proto.Message) {
			m.(*analysisv1.ItemAnalysis).Entities[0].MatchedBy = ""
		}},
		{"a name in the text without its entity", "item_analysis.fb.json", "entity_id empty", func(m proto.Message) {
			m.(*analysisv1.ItemAnalysis).NamedEntities[0].EntityId = ""
		}},
		{"a name in the text without the name", "item_analysis.fb.json", "name empty", func(m proto.Message) {
			m.(*analysisv1.ItemAnalysis).NamedEntities[1].Name = ""
		}},
		{"a place among the names in the text", "item_analysis.fb.json", "named_entities[0].type", func(m proto.Message) {
			m.(*analysisv1.ItemAnalysis).NamedEntities[0].Type = "place"
		}},
		{"the same name twice", "item_analysis.fb.json", "each once", func(m proto.Message) {
			x := m.(*analysisv1.ItemAnalysis)
			x.NamedEntities[1].EntityId = x.NamedEntities[0].EntityId
		}},
		{"unknown read reason", "item_analysis.fb.json", "read_reason", func(m proto.Message) {
			m.(*analysisv1.ItemAnalysis).ReadReason = "random"
		}},
		{"media author on a post ID", "media_analysis.tt.json", "author_id kind", func(m proto.Message) {
			m.(*analysisv1.MediaAnalysis).AuthorId = "tt:post:7400000000000000001"
		}},
		{"discovered term ID not its spelling's", "discovered_keyword.json", "differs from KeywordID(group, language, spelling)", func(m proto.Message) {
			m.(*analysisv1.DiscoveredKeyword).Spelling = "#قطع_الكهرباء"
		}},
		{"discovered term without a source", "discovered_keyword.json", "source unspecified", func(m proto.Message) {
			m.(*analysisv1.DiscoveredKeyword).Source = analysisv1.DiscoverySource_DISCOVERY_SOURCE_UNSPECIFIED
		}},
		{"discovered term score above 1", "discovered_keyword.json", "outside 0 to 1", func(m proto.Message) {
			m.(*analysisv1.DiscoveredKeyword).Score = 1.5
		}},
		{"discovered term without expiry", "discovered_keyword.json", "expires_at missing", func(m proto.Message) {
			m.(*analysisv1.DiscoveredKeyword).ExpiresAt = nil
		}},
		{"pinned term with an expiry", "discovered_keyword.json", "a pinned term has no expires_at", func(m proto.Message) {
			m.(*analysisv1.DiscoveredKeyword).Pinned = true
		}},
		{"pinned source on an unpinned term", "discovered_keyword.json", "source pinned but pinned is false", func(m proto.Message) {
			m.(*analysisv1.DiscoveredKeyword).Source = analysisv1.DiscoverySource_DISCOVERY_SOURCE_PINNED
		}},
		{"discovered term version 0", "discovered_keyword.json", "start at 1", func(m proto.Message) {
			m.(*analysisv1.DiscoveredKeyword).Version = 0
		}},
		{"discovered term in an unknown language", "discovered_keyword.json", "want ar, ar-Latn", func(m proto.Message) {
			m.(*analysisv1.DiscoveredKeyword).Language = "fa"
		}},
		{"variant in an unknown script", "keyword_variants.json", "want arabic, latin", func(m proto.Message) {
			m.(*analysisv1.KeywordVariants).Variants[0].Script = "cyrillic"
		}},
		{"variant confidence above 1", "keyword_variants.json", "confidence", func(m proto.Message) {
			m.(*analysisv1.KeywordVariants).Variants[0].Confidence = 2
		}},
		{"keyword ID not in KeywordID's form", "candidate.yt-to-fb.json", "not contracts.KeywordID's form", func(m proto.Message) {
			c := m.(*discoveryv1.Candidate)
			c.Evidence = append(c.Evidence, &discoveryv1.Evidence{KeywordId: "Baghdad"})
		}},
		{"evidence time estimate not at Iraq midnight", "candidate.yt-to-fb.json", "isn't 00:00 Iraq time", func(m proto.Message) {
			c := m.(*discoveryv1.Candidate)
			c.Evidence = append(c.Evidence, &discoveryv1.Evidence{ContentTime: &contentv1.Time{
				At: timestamppb.New(time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)), Precision: contentv1.TimePrecision_TIME_PRECISION_DAY,
			}})
		}},
		{"hour estimate not at the hour", "comment.yt.json", "start of an hour", func(m proto.Message) {
			c := m.(*contentv1.Comment)
			c.PublishedAt.Precision = contentv1.TimePrecision_TIME_PRECISION_HOUR
			c.PublishedAt.At = timestamppb.New(time.Date(2026, 11, 6, 7, 15, 0, 0, time.UTC))
		}},
		{"count without an estimate mark", "metrics.fb.json", "no exactness", func(m proto.Message) {
			m.(*contentv1.Metrics).Counts.Reactions["love"].Exactness = contentv1.CountExactness_COUNT_EXACTNESS_UNSPECIFIED
		}},
		{"post account differs from account_id", "post.tt.json", "differs from account_id", func(m proto.Message) {
			m.(*contentv1.Post).Account.Id = "tt:account:7000000000000000999"
		}},
		{"media kept under 24 hours", "media_ready.tt.json", "less than 24 hours", func(m proto.Message) {
			r := m.(*mediav1.MediaReady)
			r.DeleteAfter = timestamppb.New(r.StoredAt.AsTime().Add(6 * time.Hour))
		}},
		{"unregistered media consumer", "media_ready.tt.json", "not in the registry's consumers", func(m proto.Message) {
			m.(*mediav1.MediaReady).RequiredConsumers = []string{"analysis"}
		}},
		{"media owner kind mismatch", "media_ready.tt.json", "differs from owner_id's kind", func(m proto.Message) {
			m.(*mediav1.MediaReady).OwnerKind = "playlist"
		}},
		{"playlist item that isn't a post", "playlist.yt.json", "want post", func(m proto.Message) {
			m.(*contentv1.Playlist).Items[0].PostId = "yt:comment:Ugzfake"
		}},
		{"analysis result without the analysed version", "item_analysis.fb.json", "content_version", func(m proto.Message) {
			m.(*analysisv1.ItemAnalysis).ContentVersion = 0
		}},
		{"analysis result kind mismatch", "item_analysis.fb.json", "differs from content_id's kind", func(m proto.Message) {
			m.(*analysisv1.ItemAnalysis).Kind = "post"
		}},
		{"erasure without a scope", "erasure.tt.json", "want personal data", func(m proto.Message) {
			m.(*lifecyclev1.Erasure).Scope = lifecyclev1.ErasureScope_ERASURE_SCOPE_UNSPECIFIED
		}},
		{"erasure of an account without a replacement", "erasure.tt.json", "want tt:account:erased:<random>", func(m proto.Message) {
			m.(*lifecyclev1.Erasure).ReplacementId = ""
		}},
		{"erasure replacement on another platform", "erasure.tt.json", "want tt:account:erased:<random>", func(m proto.Message) {
			m.(*lifecyclev1.Erasure).ReplacementId = "ig:account:erased:0d9f"
		}},
		{"erasure without the owner's approval", "erasure.tt.json", "want D-098/<request reference>", func(m proto.Message) {
			m.(*lifecyclev1.Erasure).OwnerOrderRef = "owner said so"
		}},
		{"erasure of a person with a platform", "erasure.tt.json", "a person has no platform", func(m proto.Message) {
			e := m.(*lifecyclev1.Erasure)
			e.SubjectType, e.SubjectId = lifecyclev1.SubjectType_SUBJECT_TYPE_PERSON, "person:12"
		}},
		{"erasure of a person with a bad ID", "erasure.tt.json", "want person:<n>", func(m proto.Message) {
			e := m.(*lifecyclev1.Erasure)
			e.SubjectType, e.SubjectId, e.Platform, e.ReplacementId = lifecyclev1.SubjectType_SUBJECT_TYPE_PERSON, "tt:account:1", "", ""
		}},
		{"erasure outcome of another platform", "erasure_outcome.json", "answers for tt only", func(m proto.Message) {
			m.(*lifecyclev1.ErasureOutcome).Platform = "ig"
		}},
		{"erasure outcome of an unknown service", "erasure_outcome.json", "want fbs, igs", func(m proto.Message) {
			m.(*lifecyclev1.ErasureOutcome).Service = "client"
		}},
		{"erasure outcome of a person from a collector", "erasure_outcome.json", "only analysis and writer", func(m proto.Message) {
			e := m.(*lifecyclev1.ErasureOutcome)
			e.SubjectType, e.Platform = lifecyclev1.SubjectType_SUBJECT_TYPE_PERSON, ""
		}},
		{"erasure outcome that names the subject", "erasure_outcome.json", "names a subject", func(m proto.Message) {
			m.(*lifecyclev1.ErasureOutcome).RequestId = "tt:account:6900000000000000001"
		}},
		{"erasure refused without a reason", "erasure_outcome.json", "a refusal needs a reason", func(m proto.Message) {
			m.(*lifecyclev1.ErasureOutcome).Result = lifecyclev1.ErasureResult_ERASURE_RESULT_REFUSED
		}},
		{"erasure done with a reason", "erasure_outcome.json", "for a refusal only", func(m proto.Message) {
			m.(*lifecyclev1.ErasureOutcome).Reason = lifecyclev1.ErasureRefusal_ERASURE_REFUSAL_INVALID
		}},
		{"erasure outcome without its time", "erasure_outcome.json", "finished_at missing", func(m proto.Message) {
			m.(*lifecyclev1.ErasureOutcome).FinishedAt = nil
		}},
		{"erasure aliases on another platform", "erasure.tt.json", "for an account on fb only", func(m proto.Message) {
			m.(*lifecyclev1.Erasure).SubjectAliases = []string{"tt:account:6900000000000000002"}
		}},
		{"erasure alias from another platform", "erasure.fb.json", "subject_aliases[0]", func(m proto.Message) {
			m.(*lifecyclev1.Erasure).SubjectAliases[0] = "ig:account:7"
		}},
		{"erasure alias that is a post", "erasure.fb.json", "subject_aliases[1] is not an account", func(m proto.Message) {
			m.(*lifecyclev1.Erasure).SubjectAliases[1] = "fb:post:1_2"
		}},
		{"erasure alias that is the subject", "erasure.fb.json", "is subject_id itself", func(m proto.Message) {
			e := m.(*lifecyclev1.Erasure)
			e.SubjectAliases[0] = e.SubjectId
		}},
		{"erasure alias that is the replacement", "erasure.fb.json", "is a replacement", func(m proto.Message) {
			e := m.(*lifecyclev1.Erasure)
			e.SubjectAliases[1] = e.ReplacementId
		}},
		{"erasure alias twice", "erasure.fb.json", "is there twice", func(m proto.Message) {
			e := m.(*lifecyclev1.Erasure)
			e.SubjectAliases[1] = e.SubjectAliases[0]
		}},
		{"erasure with too many aliases", "erasure.fb.json", "at most 5000", func(m proto.Message) {
			e := m.(*lifecyclev1.Erasure)
			e.SubjectAliases = nil
			for i := range 5001 {
				e.SubjectAliases = append(e.SubjectAliases, fmt.Sprintf("fb:account:%d", 1000+i))
			}
		}},
		{"erasure with the handle itself", "erasure.fb.json", "64 lower-case hex digits", func(m proto.Message) {
			m.(*lifecyclev1.Erasure).SubjectHandleSha256 = "ahmaddemo7"
		}},
		{"erasure with the hash of no name", "erasure.fb.json", "the hash of no name", func(m proto.Message) {
			sum := sha256.Sum256([]byte("fb|handle|"))
			m.(*lifecyclev1.Erasure).SubjectHandleSha256 = hex.EncodeToString(sum[:])
		}},
		{"erasure with a handle's hash on another platform", "erasure.tt.json", "for an account on fb only", func(m proto.Message) {
			m.(*lifecyclev1.Erasure).SubjectHandleSha256 = strings.Repeat("0a", 32)
		}},
		{"erasure of a person with aliases", "erasure.fb.json", "a person has no subject_aliases", func(m proto.Message) {
			e := m.(*lifecyclev1.Erasure)
			e.SubjectType, e.SubjectId, e.Platform, e.ReplacementId = lifecyclev1.SubjectType_SUBJECT_TYPE_PERSON, "person:12", "", ""
		}},
		{"erasure outcome with aliases from analysis", "erasure_outcome.fb.json", "come from fbs and writer only", func(m proto.Message) {
			m.(*lifecyclev1.ErasureOutcome).Service = "analysis"
		}},
		{"erasure outcome of the writer with aliases on another platform", "erasure_outcome.json", "for an account on fb only", func(m proto.Message) {
			o := m.(*lifecyclev1.ErasureOutcome)
			o.Service, o.SubjectAliases = "writer", []string{"tt:account:6900000000000000002"}
		}},
		{"erasure refused with aliases", "erasure_outcome.fb.json", "a refusal has no subject_aliases", func(m proto.Message) {
			o := m.(*lifecyclev1.ErasureOutcome)
			o.Result, o.Reason = lifecyclev1.ErasureResult_ERASURE_RESULT_REFUSED, lifecyclev1.ErasureRefusal_ERASURE_REFUSAL_INVALID
		}},
		{"a sound's maker who isn't an account", "post.tt.json", "want an account", func(m proto.Message) {
			m.(*contentv1.Post).Audio.AuthorId = "tt:post:1"
		}},
		{"a licensed track with a maker", "post.tt.json", "original sound only", func(m proto.Message) {
			m.(*contentv1.Post).Audio.Original = proto.Bool(false)
		}},
		{"vector without a whole hash", "text_vector.json", "want 16", func(m proto.Message) {
			m.(*analysisv1.TextVector).TextHash = []byte("short")
		}},
		{"vector of a piece past the last", "text_vector.json", "want 1 to pieces", func(m proto.Message) {
			m.(*analysisv1.TextVector).Piece = 4
		}},
		{"vector of a whole text with a place", "text_vector.json", "0 for a whole text", func(m proto.Message) {
			x := m.(*analysisv1.TextVector)
			x.Piece, x.Pieces = 1, 1
		}},
		{"vector of a piece without a place", "text_vector.json", "isn't after char_start", func(m proto.Message) {
			m.(*analysisv1.TextVector).CharEnd = 1400
		}},
		{"vector of a model with a slash", "text_vector.json", "short lower-case name", func(m proto.Message) {
			m.(*analysisv1.TextVector).Model = "Example/Embedding-1"
		}},
		{"vector with values missing", "text_vector.json", "dims says 1024", func(m proto.Message) {
			m.(*analysisv1.TextVector).Dims = 1024
		}},
		{"vector without a direction", "text_vector.json", "no direction", func(m proto.Message) {
			m.(*analysisv1.TextVector).Vector = make([]byte, 8)
		}},
		{"vector without its time", "text_vector.json", "made_at missing", func(m proto.Message) {
			m.(*analysisv1.TextVector).MadeAt = nil
		}},
		{"face box outside the image", "media_faces.tt.json", "within the image", func(m proto.Message) {
			m.(*analysisv1.MediaFaces).Faces[0].Left = 0.9
		}},
		{"face without a group", "media_faces.tt.json", "want fg:<N>", func(m proto.Message) {
			m.(*analysisv1.MediaFaces).Faces[1].GroupId = ""
		}},
		{"face frame past the end", "media_faces.tt.json", "the media has 12 frames", func(m proto.Message) {
			m.(*analysisv1.MediaFaces).Faces[0].Frame = 12
		}},
		{"more faces kept than found", "media_faces.tt.json", "less than the 2 faces kept", func(m proto.Message) {
			m.(*analysisv1.MediaFaces).FacesFound = 1
		}},
		{"face link without review", "media_faces.tt.json", "needs link_review", func(m proto.Message) {
			m.(*analysisv1.MediaFaces).Faces[0].LinkReview = analysisv1.LinkReview_LINK_REVIEW_UNSPECIFIED
		}},
		{"confirmed link naming an entity", "media_faces.tt.json", "confirmed link has no link_entity_id", func(m proto.Message) {
			m.(*analysisv1.MediaFaces).Faces[0].LinkEntityId = "ent-fake-brand"
		}},
		{"pending group link without its entity", "face_group.json", "needs link_entity_id", func(m proto.Message) {
			m.(*analysisv1.FaceGroup).LinkEntityId = ""
		}},
		{"group number differs from its ID", "face_group.json", "differs from group_id", func(m proto.Message) {
			m.(*analysisv1.FaceGroup).Number = 16
		}},
		{"merged group without a target", "face_group.json", "needs merged_into", func(m proto.Message) {
			m.(*analysisv1.FaceGroup).State = analysisv1.FaceGroupState_FACE_GROUP_STATE_MERGED
		}},
		{"linked group without a person", "face_group.json", "needs person_id", func(m proto.Message) {
			g := m.(*analysisv1.FaceGroup)
			g.PersonId, g.LinkEntityId, g.LinkReview = "", "", analysisv1.LinkReview_LINK_REVIEW_UNSPECIFIED
		}},
		{"person with a bad ID", "person.json", "want person:<n>", func(m proto.Message) {
			m.(*analysisv1.Person).PersonId = "tt:account:1"
		}},
		{"person without a name", "person.json", "name empty", func(m proto.Message) {
			m.(*analysisv1.Person).Name = " "
		}},
		{"person defined by our team marked as an entity's", "person.json", "for a client entity", func(m proto.Message) {
			m.(*analysisv1.Person).DefinedByEntityId = "securebrand"
		}},
		{"person with a bad person_ref", "person.json", "want a lowercase UUID", func(m proto.Message) {
			m.(*analysisv1.Person).PersonRef = "ref-1"
		}},
		{"person merged into itself", "person.json", "merged_into is the person itself", func(m proto.Message) {
			pr := m.(*analysisv1.Person)
			pr.MergedInto, pr.WithdrawnAt = pr.PersonId, pr.CreatedAt
		}},
		{"merged person not withdrawn", "person.json", "merged_into needs withdrawn_at", func(m proto.Message) {
			m.(*analysisv1.Person).MergedInto = "person:9"
		}},
		{"confirm link without its entity", "face_proposal.json", "a client entity on CONFIRM_LINK", func(m proto.Message) {
			m.(*analysisv1.FaceProposal).LinkEntityId = ""
		}},
		{"confirm link of a face and a group", "face_proposal.json", "a face or a group, and person_id", func(m proto.Message) {
			m.(*analysisv1.FaceProposal).FaceId = "face:9"
		}},
		{"merge into itself", "face_proposal.json", "a different into_group_id", func(m proto.Message) {
			a := m.(*analysisv1.FaceProposal)
			a.Kind, a.LinkEntityId, a.IntoGroupId = analysisv1.FaceProposalKind_FACE_PROPOSAL_KIND_MERGE, "", a.GetGroupId()
		}},
		{"open proposal with a decision time", "face_proposal.json", "decided_at is set exactly", func(m proto.Message) {
			m.(*analysisv1.FaceProposal).DecidedAt = m.(*analysisv1.FaceProposal).GetCreatedAt()
		}},
		{"bad proposal id", "face_proposal.json", "want prop:<n>", func(m proto.Message) {
			m.(*analysisv1.FaceProposal).ProposalId = "17"
		}},
		{"add with a keyword ID", "keyword_action.add.json", "ADD needs spelling, group and language", func(m proto.Message) {
			m.(*portalv1.KeywordAction).KeywordId = "telecom:ar:x"
		}},
		{"add without a language", "keyword_action.add.json", "ADD needs spelling, group and language", func(m proto.Message) {
			m.(*portalv1.KeywordAction).Language = ""
		}},
		{"keyword action in an unknown language", "keyword_action.add.json", "want ar, ar-Latn", func(m proto.Message) {
			m.(*portalv1.KeywordAction).Language = "fr"
		}},
		{"every-group block by an organisation", "keyword_action.add.json", "only our admin and team block or unblock in every group", func(m proto.Message) {
			a := m.(*portalv1.KeywordAction)
			a.Action, a.Group, a.ActorRole, a.ActorEntityId = portalv1.KeywordActionType_KEYWORD_ACTION_TYPE_BLOCK, "", portalv1.ActorRole_ACTOR_ROLE_ORG_ADMIN, "org-demo-telecom"
		}},
		{"remove by words", "keyword_action.add.json", "REMOVE needs keyword_id only", func(m proto.Message) {
			m.(*portalv1.KeywordAction).Action = portalv1.KeywordActionType_KEYWORD_ACTION_TYPE_REMOVE
		}},
		{"override with a wrong keyword ID", "keyword_override.json", "differs from KeywordID", func(m proto.Message) {
			m.(*analysisv1.KeywordOverride).KeywordId = "telecom:ar:other"
		}},
		{"pin on every group", "keyword_override.json", "a pin needs a group", func(m proto.Message) {
			o := m.(*analysisv1.KeywordOverride)
			o.Kind, o.Group, o.KeywordId = analysisv1.KeywordOverrideKind_KEYWORD_OVERRIDE_KIND_PIN, "", ""
		}},
		{"face action by e-mail", "face_action.link.json", "never empty or an e-mail", func(m proto.Message) {
			m.(*portalv1.FaceAction).ActorUserId = "someone@example.com"
		}},
		{"org user claiming the staff entity", "face_action.link.json", "for our admin and team", func(m proto.Message) {
			m.(*portalv1.FaceAction).ActorEntityId = "securebrand"
		}},
		{"link of a face and a group at once", "face_action.link.json", "one face or one group", func(m proto.Message) {
			m.(*portalv1.FaceAction).GroupIds = []string{"fg:15"}
		}},
		{"follow of the account itself", "follow.tt.json", "the monitored account itself", func(m proto.Message) {
			m.(*contentv1.Follow).Person.Id = "tt:account:7000000000000000001"
		}},
		{"follow without a direction", "follow.tt.json", "direction unspecified", func(m proto.Message) {
			m.(*contentv1.Follow).Direction = contentv1.FollowDirection_FOLLOW_DIRECTION_UNSPECIFIED
		}},
		{"estimate on supporting signals only", "account_location.tt.json", "supporting signals never place an account alone", func(m proto.Message) {
			l := m.(*analysisv1.AccountLocation)
			l.Signals = l.Signals[2:3]
		}},
		{"stated basis without a stated signal", "account_location.tt.json", "a stated basis needs a stated signal", func(m proto.Message) {
			m.(*analysisv1.AccountLocation).Basis = analysisv1.LocationBasis_LOCATION_BASIS_STATED
		}},
		{"city on an estimate", "account_location.tt.json", "city comes only from a stated signal", func(m proto.Message) {
			m.(*analysisv1.AccountLocation).City = "Erbil"
		}},
		{"subdivision of another country", "account_location.fb.json", "is not in country", func(m proto.Message) {
			m.(*analysisv1.AccountLocation).SubdivisionCode = "TR-34"
		}},
		{"unknown basis with a country", "account_location.fb.json", "an unknown basis has no country", func(m proto.Message) {
			m.(*analysisv1.AccountLocation).Basis = analysisv1.LocationBasis_LOCATION_BASIS_UNKNOWN
		}},
		{"audience share of 3 commenters", "audience_mix.fb.json", "fewer than 5 go in other", func(m proto.Message) {
			m.(*analysisv1.AudienceMix).Countries[1].Commenters = 3
		}},
		{"estimate with a stated signal", "account_location.tt.json", "an estimated basis has no stated signal", func(m proto.Message) {
			l := m.(*analysisv1.AccountLocation)
			l.Signals = append(l.Signals, &analysisv1.LocationSignal{Kind: analysisv1.LocationSignalKind_LOCATION_SIGNAL_KIND_BIO, CountryCode: "TR", Count: 1, Weight: 0.1})
		}},
		{"audience language not on the list", "audience_mix.fb.json", "want iraqi, gulf", func(m proto.Message) {
			m.(*analysisv1.AudienceMix).Languages[0].Value = "Iraqi Arabic"
		}},
		{"audience shares over 1", "audience_mix.fb.json", "more than 1", func(m proto.Message) {
			m.(*analysisv1.AudienceMix).Languages[0].Share = 0.9
		}},
		{"client sources with a page ID", "client_sources.json", "want <platform>:account:<native id>", func(m proto.Message) {
			m.(*portalv1.ClientSources).Accounts[0].AccountId = "fb:post:100000000000001"
		}},
		{"client sources out of order", "client_sources.json", "must be sorted, each once", func(m proto.Message) {
			c := m.(*portalv1.ClientSources)
			c.Accounts[0], c.Accounts[1] = c.Accounts[1], c.Accounts[0]
		}},
		{"client sources twice the same page", "client_sources.json", "must be sorted, each once", func(m proto.Message) {
			c := m.(*portalv1.ClientSources)
			c.Accounts[1].AccountId = c.Accounts[0].AccountId
		}},
		{"client sources without a role", "client_sources.json", "role unspecified", func(m proto.Message) {
			m.(*portalv1.ClientSources).Accounts[1].Role = portalv1.SourceRole_SOURCE_ROLE_UNSPECIFIED
		}},
		{"closed client with accounts", "client_sources.json", "a closed client has no accounts", func(m proto.Message) {
			m.(*portalv1.ClientSources).Closed = true
		}},
		{"client sources by a name", "client_sources.json", "lower-case UUID", func(m proto.Message) {
			m.(*portalv1.ClientSources).ClientId = "Demo Telecom"
		}},
		{"client sources with an erased account", "client_sources.json", "never a source", func(m proto.Message) {
			m.(*portalv1.ClientSources).Accounts[0].AccountId = "fb:account:erased:9f2c4e6a8b0d1f3e"
		}},
		{"outcome without a result", "face_action_outcome.json", "result unspecified", func(m proto.Message) {
			m.(*analysisv1.FaceActionOutcome).Result = analysisv1.FaceActionResult_FACE_ACTION_RESULT_UNSPECIFIED
		}},
		{"client sources with an unknown role", "client_sources.json", "not in SourceRole", func(m proto.Message) {
			m.(*portalv1.ClientSources).Accounts[0].Role = 9
		}},
		{"outcome with an unknown result", "face_action_outcome.json", "not in FaceActionResult", func(m proto.Message) {
			m.(*analysisv1.FaceActionOutcome).Result = 2
		}},
		{"outcome with an unknown reason", "face_action_outcome.json", "not in FaceActionRefusal", func(m proto.Message) {
			m.(*analysisv1.FaceActionOutcome).Reason = 7
		}},
		{"tracked names out of order", "tracked_names.json", "must be sorted, each once", func(m proto.Message) {
			n := m.(*portalv1.TrackedNames)
			n.Names[0], n.Names[1] = n.Names[1], n.Names[0]
		}},
		{"a tracked name twice", "tracked_names.json", "must be sorted, each once", func(m proto.Message) {
			n := m.(*portalv1.TrackedNames)
			n.Names[1].Text = n.Names[0].Text
		}},
		{"a tracked name of signs only", "tracked_names.json", "2 to 80 characters once folded", func(m proto.Message) {
			m.(*portalv1.TrackedNames).Names[0].Text = "!!"
		}},
		{"a tracked name with space around it", "tracked_names.json", "space around the text", func(m proto.Message) {
			m.(*portalv1.TrackedNames).Names[0].Text = " demotel"
		}},
		{"a tracked name over two lines", "tracked_names.json", "a control character", func(m proto.Message) {
			m.(*portalv1.TrackedNames).Names[0].Text = "demo\ntel"
		}},
		{"a tracked name too long", "tracked_names.json", "101 characters, at most 100", func(m proto.Message) {
			m.(*portalv1.TrackedNames).Names[2].Text = strings.Repeat("ن", 101)
		}},
		{"a tracked name too long once folded", "tracked_names.json", "2 to 80 characters once folded", func(m proto.Message) {
			m.(*portalv1.TrackedNames).Names[2].Text = strings.Repeat("ن", 81)
		}},
		{"tracked names without their time", "tracked_names.json", "sent_at missing", func(m proto.Message) {
			m.(*portalv1.TrackedNames).SentAt = nil
		}},
		{"a brand by its name", "tracked_brand.json", "brand_ref: want a lower-case UUID", func(m proto.Message) {
			m.(*portalv1.TrackedBrand).BrandRef = "demotel"
		}},
		{"a person as a brand", "tracked_brand.json", "type: want brand", func(m proto.Message) {
			m.(*portalv1.TrackedBrand).Type = "person_public"
		}},
		{"a brand's English name twice", "tracked_brand.json", "name_en: the name itself", func(m proto.Message) {
			b := m.(*portalv1.TrackedBrand)
			b.NameEn = b.Name
		}},
		{"a brand's English name among its spellings", "tracked_brand.json", "the name itself", func(m proto.Message) {
			b := m.(*portalv1.TrackedBrand)
			b.NameEn = b.Spellings[0]
		}},
		{"a one-letter English name", "tracked_brand.json", "name_en: ", func(m proto.Message) {
			m.(*portalv1.TrackedBrand).NameEn = "D"
		}},
		{"a brand without a name", "tracked_brand.json", "name: a name must have", func(m proto.Message) {
			m.(*portalv1.TrackedBrand).Name = ""
		}},
		{"a brand's name among its spellings", "tracked_brand.json", "spellings[0]: the name itself", func(m proto.Message) {
			b := m.(*portalv1.TrackedBrand)
			b.Name = b.Spellings[0]
		}},
		{"a brand's spellings out of order", "tracked_brand.json", "sorted, each once", func(m proto.Message) {
			s := m.(*portalv1.TrackedBrand).Spellings
			s[0], s[1] = s[1], s[0]
		}},
		{"a brand with too many spellings", "tracked_brand.json", "51 spellings: at most 50", func(m proto.Message) {
			b := m.(*portalv1.TrackedBrand)
			b.Spellings = nil
			for i := range 51 {
				b.Spellings = append(b.Spellings, fmt.Sprintf("demo%02d", i))
			}
		}},
		{"a linked brand without its entity", "tracked_brand_entity.json", "entity_id is set exactly when", func(m proto.Message) {
			m.(*analysisv1.TrackedBrandEntity).EntityId = ""
		}},
		{"a brand under review with an entity", "tracked_brand_entity.json", "entity_id is set exactly when", func(m proto.Message) {
			m.(*analysisv1.TrackedBrandEntity).State = analysisv1.TrackedBrandState_TRACKED_BRAND_STATE_UNDER_REVIEW
		}},
		{"a refused brand without a reason", "tracked_brand_entity.json", "reason is set exactly when", func(m proto.Message) {
			e := m.(*analysisv1.TrackedBrandEntity)
			e.State, e.EntityId, e.KnownSince = analysisv1.TrackedBrandState_TRACKED_BRAND_STATE_REFUSED, "", nil
		}},
		{"a brand known only later", "tracked_brand_entity.json", "known_since is after decided_at", func(m proto.Message) {
			e := m.(*analysisv1.TrackedBrandEntity)
			e.KnownSince = timestamppb.New(e.DecidedAt.AsTime().Add(time.Minute))
		}},
		{"a brand's own ID among its former ones", "tracked_brand_entity.json", "former_entity_ids[1]: each once", func(m proto.Message) {
			e := m.(*analysisv1.TrackedBrandEntity)
			e.FormerEntityIds = append(e.FormerEntityIds, e.EntityId)
		}},
		{"a brand answer with an unknown state", "tracked_brand_entity.json", "not in TrackedBrandState", func(m proto.Message) {
			m.(*analysisv1.TrackedBrandEntity).State = 9
		}},
		{"a brand answer to no record", "tracked_brand_entity.json", "brand_event_id empty", func(m proto.Message) {
			m.(*analysisv1.TrackedBrandEntity).BrandEventId = ""
		}},
		{"a keyword refusal without a reason", "keyword_action_outcome.json", "reason is set exactly when", func(m proto.Message) {
			m.(*analysisv1.KeywordActionOutcome).Reason = analysisv1.KeywordActionRefusal_KEYWORD_ACTION_REFUSAL_UNSPECIFIED
		}},
		{"an applied keyword action with a reason", "keyword_action_outcome.json", "reason is set exactly when", func(m proto.Message) {
			m.(*analysisv1.KeywordActionOutcome).Result = analysisv1.KeywordActionResult_KEYWORD_ACTION_RESULT_APPLIED
		}},
		{"a keyword outcome with an unknown reason", "keyword_action_outcome.json", "not in KeywordActionRefusal", func(m proto.Message) {
			m.(*analysisv1.KeywordActionOutcome).Reason = 99
		}},
		{"a keyword outcome by a word", "keyword_action_outcome.json", "keyword_id: want KeywordID", func(m proto.Message) {
			m.(*analysisv1.KeywordActionOutcome).KeywordId = "a word"
		}},
		{"applied answer without a state", "client_sources_applied.json", "state unspecified", func(m proto.Message) {
			m.(*analysisv1.ClientSourcesApplied).State = analysisv1.ClientSourcesState_CLIENT_SOURCES_STATE_UNSPECIFIED
		}},
		{"applied answer naming no record", "client_sources_applied.json", "one names the record answered", func(m proto.Message) {
			a := m.(*analysisv1.ClientSourcesApplied)
			a.AppliedEventId, a.Accounts, a.LeftOut = "", 0, 0
		}},
		{"applied answer counting with no set", "client_sources_applied.json", "accounts and left_out are 0", func(m proto.Message) {
			a := m.(*analysisv1.ClientSourcesApplied)
			a.AppliedEventId, a.RejectedEventId = "", "00000000-0000-4000-8000-0000000000aa:2026-12-21T02:00:00Z"
		}},
		{"closed client counting pages", "client_sources_applied.json", "a closed client has no accounts", func(m proto.Message) {
			m.(*analysisv1.ClientSourcesApplied).State = analysisv1.ClientSourcesState_CLIENT_SOURCES_STATE_CLOSED
		}},
		{"refusal without a reason", "face_action_outcome.json", "a refusal needs a reason", func(m proto.Message) {
			m.(*analysisv1.FaceActionOutcome).Reason = analysisv1.FaceActionRefusal_FACE_ACTION_REFUSAL_UNSPECIFIED
		}},
		{"applied with a reason", "face_action_outcome.json", "reason is for a refusal only", func(m proto.Message) {
			m.(*analysisv1.FaceActionOutcome).Result = analysisv1.FaceActionResult_FACE_ACTION_RESULT_APPLIED
		}},
		{"link without a person", "face_action.link.json", "one face or one group, and person_id", func(m proto.Message) {
			m.(*portalv1.FaceAction).PersonId = ""
		}},
		{"seed by an organisation", "face_action.link.json", "only our admin and team seed", func(m proto.Message) {
			a := m.(*portalv1.FaceAction)
			a.Action, a.PersonId = portalv1.FaceActionType_FACE_ACTION_TYPE_DEFINE, ""
			a.PersonRef, a.DisplayName, a.SeedAccountId = "6f1c2d3e-4b5a-4c6d-8e7f-0a1b2c3d4e5f", "Example", "tt:account:7000000000000000001"
		}},
		{"merge people by an organisation", "face_action.link.json", "only our admin and team merge people", func(m proto.Message) {
			a := m.(*portalv1.FaceAction)
			a.Action, a.FaceIds, a.TargetPersonId = portalv1.FaceActionType_FACE_ACTION_TYPE_MERGE_PERSONS, nil, "person:9"
		}},
		{"move of no face", "face_action.move.json", "MOVE needs face_ids", func(m proto.Message) {
			m.(*portalv1.FaceAction).FaceIds = nil
		}},
		{"move from a group and a person", "face_action.move.json", "one of from_group_id or from_person_id", func(m proto.Message) {
			m.(*portalv1.FaceAction).FromPersonId = "person:4"
		}},
		{"move of one face twice", "face_action.move.json", "names face:102 twice", func(m proto.Message) {
			m.(*portalv1.FaceAction).FaceIds = []string{"face:102", "face:103", "face:102"}
		}},
		{"move of more than 200 faces", "face_action.move.json", "200 faces at most, not 201", func(m proto.Message) {
			m.(*portalv1.FaceAction).FaceIds = faceIDs(MaxMoveFaces + 1)
		}},
		{"group score above 1", "media_faces.tt.json", "group_score is 0 to 1", func(m proto.Message) {
			m.(*analysisv1.MediaFaces).Faces[1].GroupScore = 1.2
		}},
		{"outcome with a malformed group", "face_action_outcome.move.json", "is not fg:<N>", func(m proto.Message) {
			m.(*analysisv1.FaceActionOutcome).GroupId = "391"
		}},
		{"refusal with a group", "face_action_outcome.json", "group_id is for an applied action only", func(m proto.Message) {
			m.(*analysisv1.FaceActionOutcome).GroupId = "fg:391"
		}},
		{"undo of itself", "face_action.link.json", "another action's UUID", func(m proto.Message) {
			a := m.(*portalv1.FaceAction)
			a.Action, a.UndoneActionId = portalv1.FaceActionType_FACE_ACTION_TYPE_UNDO, a.ActionId
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, fn := load(t, filepath.Join("..", "samples", tc.sample))
			tc.mutate(m)
			err := fn(m, Options{Production: true})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error containing %q, got %v", tc.want, err)
			}
		})
	}
}

// A capped discovery outcome is fine outside production (tests and the
// canary).
func TestCapAllowedOutsideProduction(t *testing.T) {
	m, fn := load(t, "../samples/candidate.yt-to-fb.json")
	m.(*discoveryv1.Candidate).Outcome = discoveryv1.Outcome_OUTCOME_CAPPED
	if err := fn(m, Options{Production: false}); err != nil {
		t.Fatalf("tests and the canary should allow CAPPED: %v", err)
	}
}

// A collector's canary runs in production and may cap discovery (D-012).
func TestCapAllowedInACanary(t *testing.T) {
	m, fn := load(t, "../samples/candidate.yt-to-fb.json")
	c := m.(*discoveryv1.Candidate)
	c.Outcome = discoveryv1.Outcome_OUTCOME_CAPPED
	c.Source = discoveryv1.Source_SOURCE_LOCATION_PAGE
	c.Evidence = append(c.Evidence, &discoveryv1.Evidence{
		KeywordId:   contracts.KeywordID("baghdad", "ar", "بَغْدَاد"),
		ContentTime: &contentv1.Time{At: timestamppb.New(time.Date(2026, 11, 2, 21, 0, 0, 0, time.UTC)), Precision: contentv1.TimePrecision_TIME_PRECISION_DAY},
	})
	if err := fn(m, Options{Production: true, Canary: true}); err != nil {
		t.Fatalf("a canary should allow CAPPED: %v", err)
	}
}

// An organisation whose pages are not found yet sends an open record with
// no accounts; that is valid.
func TestClientSourcesOpenAndEmpty(t *testing.T) {
	pm, fn := load(t, "../samples/client_sources.json")
	m := pm.(*portalv1.ClientSources)
	m.Accounts, m.Closed = nil, false
	if err := fn(m, Options{Production: true}); err != nil {
		t.Fatalf("open with no accounts: %v", err)
	}
}

// No organisation follows a name yet, or none does any more: valid.
func TestTrackedNamesEmpty(t *testing.T) {
	pm, fn := load(t, "../samples/tracked_names.json")
	m := pm.(*portalv1.TrackedNames)
	m.Names = nil
	if err := fn(m, Options{Production: true}); err != nil {
		t.Fatalf("an empty set: %v", err)
	}
}

// The limits, and that a problem never repeats a name: consumers log it.
func TestTrackedNamesLimits(t *testing.T) {
	set := func(n, chars int) *portalv1.TrackedNames {
		m := &portalv1.TrackedNames{EventId: "e", SentAt: timestamppb.Now()}
		for i := range n {
			m.Names = append(m.Names, &portalv1.TrackedName{Text: fmt.Sprintf("%05d", i) + strings.Repeat("ن", chars-5)})
		}
		return m
	}
	for _, c := range []struct {
		n, chars int
		want     string
	}{
		{10_000, 30, ""},
		{10_001, 5, "10001 names: at most 10000"},
		{10_000, 60, "bytes: at most 900000"},
	} {
		err := TrackedNames(set(c.n, c.chars), Options{})
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%d names of %d characters: %v", c.n, c.chars, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%d names of %d characters: got %v, want %q", c.n, c.chars, err, c.want)
		}
	}
	bad := &portalv1.TrackedNames{Names: []*portalv1.TrackedName{{Text: "zz-secret\t"}, {Text: " aa-secret"}, {Text: "aa-secret" + strings.Repeat("x", 100)}}}
	if err := TrackedNames(bad, Options{}); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("a problem must not repeat a name: %v", err)
	}
}

// A MOVE of one face, and of exactly MaxMoveFaces, passes (v1.19.0).
func TestMoveFaces(t *testing.T) {
	for _, n := range []int{1, MaxMoveFaces} {
		m, fn := load(t, "../samples/face_action.move.json")
		m.(*portalv1.FaceAction).FaceIds = faceIDs(n)
		if err := fn(m, Options{Production: true}); err != nil {
			t.Fatalf("%d faces: %v", n, err)
		}
	}
}

func faceIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("face:%d", i+100)
	}
	return ids
}
