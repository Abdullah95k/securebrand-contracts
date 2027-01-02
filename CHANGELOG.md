# Changelog

All notable changes to the contract. Fields are only ever added; a breaking change is a new major version.

## v1.21.0, 3 January 2027

Additive. Names that stand in a text are found by rules too, because a model that reads the text leaves some out (asked for by the analysis session, its use confirmed by the client session, 2 Jan).

- `ItemAnalysis.named_entities` (field 40, `NamedEntity`: entity_id, name, type): names of more than one word of public people, organizations, media outlets and brands that stand clearly in the item's own text. A name can be in `entities` as well: count an entity once per item. Without sentiment.
- Filled from the day that sb-analysis names; earlier items aren't filled in later.
- Conformance, sample and tests.

## v1.20.0, 27 December 2026

Additive. A vector for every text, so that posts, comments and what the AI wrote about images and videos are found by their meaning (asked for by the owner, designed with the analysis session, 27 Dec).

- New topic `analysis.text_vectors.v1` (`TextVector`, key: the text's hash, piece, dims and model). The vector belongs to the text and names no item, account or text. Not compacted, kept 3 days: a lost vector is made again from the text in ClickHouse.
- `TextVectorKey` in `vector.go` makes the record's key.
- Conformance, sample and tests.

## v1.19.1, 26 December 2026

No field is new. How a share of all comments is worked out from those that were read (asked for by the client session, answered by the analysis session, 26 Dec).

- `ItemAnalysis.read_reason`: a comment of the sample that climbs into its post's top later is sent once more with "top" and a higher `analysis_version`. Before, it kept "sample" and was then counted for ten although it is one of the most liked. Holds from the version of sb-analysis that names v1.19.1.
- An empty `read_reason` (before v1.6.0) doesn't say that a comment was drawn: until 11 November 2026 comments were read without a draw. `InCommentSample` in `sample.go` tells from the `content_id` alone: the first 53 bits of SHA-256 of "sb-analysis sample:" and the ID, as a fraction, below the share (0.10).

## v1.19.0, 26 December 2026

Additive. Wrong faces in a number are found and moved together (asked for by the owner, designed with the client and analysis sessions, 26 Dec).

- `FaceAction` MOVE takes up to 200 `face_ids` of one group or person, all or none, and one UNDO takes them back. Without a target they go into one new group together. The portal sends more than one face only once sb-analysis reads v1.19.0. `MaxMoveFaces` in the conformance package.
- `Face.group_score`: how alike a face is to the other faces of its group, so that the least alike can be shown first.
- `FaceActionOutcome.group_id`: the group the action made.
- Conformance, samples and tests.

## v1.18.0, 25 December 2026

Additive. A deletion request finds a Facebook commenter under all their IDs. Facebook gives most commenters a new code ("pfbid...") almost every day, so one ID finds only a day of their comments (designed with the client session, 25 Dec; no request was sent before).

- `Erasure.subject_aliases`: further IDs of the same person, all under the one `replacement_id`. The whole list in every record, at most 5,000.
- `Erasure.subject_handle_sha256`: the hash of the person's Facebook address name, for later content too. A hash, because the name is often the real one and the record stays for good. `FacebookHandleSHA256` in `handle.go`, with the same rule for ClickHouse and PostgreSQL.
- `ErasureOutcome.subject_aliases`: what fbs and the writer found and the record did not name. The sender sends the record again with these added.
- A stored comment or post that stands under a replacement never gets an author back from a later reading, whatever ID that carries.
- Comments only: a `FaceAction` DEFINE that was undone may leave the topic, the portal never undoes an UNDO, and `Person.name` is "withdrawn" once the naming was undone.
- Conformance, samples and tests.

## v1.17.1, 25 December 2026

Comments only, no change of data. How the name in a face action leaves Kafka, and a person's number (found by the client and analysis sessions, 25 Dec; no face action was sent before).

- `portal.face_actions.v1` is compacted. The client sends a record without a value, twice, the second more than an hour after the first, for every DEFINE of an erased person and of everyone merged into them, and for every refused DEFINE.
- `person:<n>` is worked out from `person_ref` (the first 53 bits of its SHA-256) instead of given by order, so reading the topic again gives the same people.
- `FaceAction.occurred_at` is the portal server's time. sb-analysis refuses an action on something made more than five minutes after it.
- `version` in the four face messages, `KeywordVariants`, `DiscoveredKeyword` and `KeywordOverride` grows with each change, not always by one, so that a record made after a restore is always newer than one from before it.

## v1.17.0, 22 December 2026

Additive. How the portal learns a brand's entity ID, and what became of a keyword action (both asked for by the client session, designed with the analysis session, 22 Dec).

- New compacted topic `portal.tracked_brands.v1`, keyed by a random `brand_ref`, with `TrackedBrand`: a brand's type, its Arabic and English name and its spellings, never who follows it. It decides nothing about which comments are read: that stays with `TrackedNames` and its limits.
- New compacted topic `analysis.tracked_brand_entities.v1`, same key, with `TrackedBrandEntity`: linked with its `entity_id` and since when readings can name it, under review by our team, or refused with a class from a fixed list. The latest value holds, because two entities can turn out to be one; it also lists the IDs the entity had before, which older readings carry.
- New compacted topic `analysis.keyword_action_outcomes.v1`, keyed by the action ID, with `KeywordActionOutcome`: applied, unchanged or refused with a class from a fixed list. One outcome per action, repeated unchanged.
- Comments only, no change of data: the values of `EntityMention.type` (with `position`) and `aspect`, `ItemAnalysis.ad_type` and `legal`, and when `read_reason` is `brand` and that it doesn't change later.
- Conformance, samples and tests for the three messages.

## v1.16.0, 22 December 2026

Additive. The names clients follow, without saying whose they are (owner D-112, 22 Dec).

- New compacted topic `portal.tracked_names.v1`, one key (`all`), with `TrackedNames` in `proto/securebrand/portal/v1/tracked_names.proto`: the whole current set of spellings over all organisations. sb-analysis reads every comment that names one, once the owner has seen what that costs.
- `names.go`: how a name matches a text (`NameTokens`, `NameForms`, `NameIndex`), one rule for the portal, which counts mentions, and sb-analysis, which reads comments. It is the portal's rule: whole words after `FoldKeyword`, with the short words Arabic attaches in front of a word of four letters or more.
- Conformance: a time, at most 10,000 names of at most 100 characters (2 to 80 once folded) and 900,000 bytes in all, sorted, each once, no control characters, no space around a name. With a sample and tests.
- `ERASURE_RESULT_DONE`'s comment says what is left after it: raw answers kept for 30 days at most may go by that rule, and backups are never rewritten. No change of data.

## v1.15.0, 22 December 2026

Additive. Each service's answer to an erasure, and who made a sound (owner D-098; both found by the client session, 22 Dec).

- New compacted topic `lifecycle.erasure_outcomes.v1`, keyed `<request_id>:<service>`, with `ErasureOutcome` in `proto/securebrand/lifecycle/v1/erasure_outcome.proto`: done, nothing held, or refused with a class from a fixed list, and when. Sent only once the record was applied, so no answer always means "not yet". For an account its platform's collector, sb-analysis and the platform's writer answer; for a person known by their face, sb-analysis and the writer. It never names the subject or the replacement.
- `Erasure.request_id`'s comment says what services already rely on: one record, one subject, one request ID. No change of data.
- `AudioRef` takes `author_id` (5): the account that made an original sound. `Audio.author`'s comment asks collectors to fill its ID. Without it an erasure can't find the maker's name, the title made from it, or the cover, which is often their profile picture.
- Conformance: a known service, a collector for its own platform only, no collector for a person, a reason exactly when refused, a time, no subject in the request ID; a sound's maker is an account, on an original sound only. With a sample and tests.

## v1.14.0, 22 December 2026

Additive. Three analyses of images (owner D-109, 22 Dec), designed by the analysis session.

- `MediaAnalysis` takes `screenshot` (28), `news_card` (29) and `qr_codes` (30), with the messages `CustomerScreenshot`, `NewsCard` and `QrCode` and their kinds. All three are unset or empty until sb-analysis switches them on, and stay so on older results.
  - **Screenshot:** a customer's problem (speed test, no signal, app error, failed payment, support chat), the company or app, and the values that can be read. Never a customer's name or number.
  - **News card:** what is written on a news or quote card, and the page it names. It never says that the page published it, nor whether it is true. The comparison with that page's own posts comes in a later version.
  - **QR codes:** read by a library, not the AI; the link is never opened, a Wi-Fi password and a login secret are never kept. The domain and the E.164 number are in a standard form, for matching.
- `Reason`'s comment lists the class `stalled`, which igs and tks already send. No change of data.
- Conformance: a kind inside its enum and a confidence from 0 to 1; no long number in a screenshot's error text; a currency only with an amount; a card has its words, and a full date or none; what each QR kind needs, no login secret, no whole Wi-Fi code, no code twice. With samples and tests.

## v1.13.0, 21 December 2026

Additive. Each organisation's sources from the portal, and the outcome of each face action (owner D-102, 21 Dec; asked for by the client session, reviewed with the analysis session).

- New compacted topic `portal.client_sources.v1`, one partition, keyed by the organisation's ID, with `ClientSources` and `SourceAccount` in `proto/securebrand/portal/v1/client_sources.proto`: the organisation's whole current set of account IDs in the contract's form, sorted in byte order, each once, each with a `SourceRole` (OWN or WATCHED, stored only). A record replaces the set (stored, and applied only while sb-analysis's apply switch is on; a dropped page keeps its row, marked removed); `closed` closes the client (no accounts; no tombstone on this topic). A record that fails the contract is passed over and the last good set stays. No names, list kinds or links; never a request to collect.
- New compacted topic `analysis.client_sources_applied.v1`, keyed by the organisation's ID, with `ClientSourcesApplied` in `proto/securebrand/analysis/v1/client_sources_applied.proto`: the portal record whose set sb-analysis holds, its state (stored, applied or closed), the latest record passed over, and counts of pages and erased accounts left out. No account IDs. The portal widens scope only on APPLIED with its latest record.
- New compacted topic `analysis.face_action_outcomes.v1`, keyed by the action ID, with `FaceActionOutcome`: applied or refused, a refusal class from a fixed list (out of scope, not found, proposal not open, not allowed, invalid, conflict), the time and provenance. A replay repeats the first outcome unchanged; out of scope is answered first for an organisation. No names and no text.
- `MediaFaces`'s comment corrected: a group's merge or link also republishes each media item of the group (the new group_id, or match LINKED; a face that follows its group has no person_id).
- Conformance: `ClientSources` (a lower-case UUID client, `<platform>:account:<id>` accounts sorted and unique, never an erased replacement ID, a role on each, no accounts when closed; open with no accounts is valid) `FaceActionOutcome` (a reason exactly when refused) and `ClientSourcesApplied` (a record named, no counts without a held set, none when closed); enum values must be in their enums. With samples.

## v1.12.0, 21 December 2026

Additive. Where accounts and audiences are from (owner D-101, 20 Dec).

- New topic `content.follow.v1` with `Follow` in `proto/securebrand/content/v1/follow.proto`: one person on a monitored account's followers or following list, keyed by the monitored account's ID (`Envelope.kind` "follow", `Envelope.id` that account). TikTok only today. New message kind `follow` in registry/platforms.yaml.
- New compacted topic `analysis.account_location.v1` with `AccountLocation` in `proto/securebrand/analysis/v1/location.proto`, keyed by the account ID: the country (and, when known, ISO 3166-2 subdivision; a city only from a stated signal), whether it is stated or estimated, a confidence, and the signals behind it. Signals carry no text. A tombstone follows the account's erasure.
- New compacted topic `analysis.audience_mix.v1` with `AudienceMix`, keyed by the account ID: who comments on an account's posts over a window, as shares by country and by dialect or language. No commenter is named; a value with fewer than 5 commenters goes in "other".
- Conformance: `Follow`, `AccountLocation` (supporting signals never place an account alone: a stated basis needs a stated signal, an estimated one a network signal and no stated signal at all), `AudienceMix` (languages from a fixed list or ISO 639), with samples. Reviewed by the analysis session.

## v1.11.0, 20 December 2026

Additive. Two fields on `Person` for the portal's face actions (REQ-028, F5), asked for by the analysis session.

- `person_ref` (12): the UUID of the portal's DEFINE that created the person, so the portal finds which `person:<n>` its request became.
- `merged_into` (13): set with `withdrawn_at` when MERGE_PERSONS merged the person into another; readers send links to that person. An UNDO clears both.
- Conformance: `person_ref` is a lowercase UUID; `merged_into` is another `person:<n>` and needs `withdrawn_at`.

## v1.10.0, 20 December 2026

Additive. The portal's keywords page (owner, client CD-126; D-094, D-095, REQ-027).

- New topic `portal.keyword_actions.v1` from the client service, kept for good, keyed by the action ID, with `KeywordAction` in `proto/securebrand/portal/v1/keyword_actions.proto`: add (a pinned new term), pin, unpin, block, unblock and remove (end now; may be found again). sb-analysis consumes it and refuses actions on the owner's own list. Block and unblock in every group (empty group) are for our admin and team only; sb-analysis accepts organisation users only once keyword groups are linked to client entities.
- New compacted topic `analysis.keyword_overrides.v1`, keyed by the override ID (`kwo:<n>`), with `KeywordOverride`: each pin or block with its note, the action that set it, and `lifted_at` once lifted, so the portal lists live blocks and can undo them.
- Conformance: `conformance.KeywordAction` and `KeywordOverride`, with samples; `FaceAction` and `KeywordAction` share the actor checks.

## v1.9.0, 20 December 2026

Additions only; every v1.8.0 record is still valid. Faces (owner D-095 and D-097, REQ-028), in the shape agreed with the analysis session (face plan, section 6), with the master's rule for links made by client entities (20 Dec).

- Three compacted topics from sb-analysis, in `proto/securebrand/analysis/v1/faces.proto`:
  - `analysis.media_faces.v1` (`MediaFaces`, key: media ID): the faces kept in one image or video, each with its box, quality, crop's object key, unknown group (`fg:<N>`), match and, when linked on its own, its person.
  - `analysis.face_groups.v1` (`FaceGroup`, key: group ID): every "Unknown person #N", with its state, person and merge target. Never a tombstone.
  - `analysis.persons.v1` (`Person`, key: person ID): every known person. A tombstone means the person was erased (D-098).
- Vectors and crop bytes never go on Kafka; proposals and actions stay in sb-analysis.
- `LinkReview` and `link_entity_id` on `Face` and `FaceGroup`: a client entity's user may link faces in media from the sources it monitors. The link is `PENDING` and shown to that entity only until our team confirms it (`CONFIRMED`, used for matching) or rejects it (`REJECTED`, still shown to that entity, marked as not confirmed by SecureBrand).
- Erasure: an erased account's profile pictures get a tombstone on `analysis.media_faces.v1`; its other media keep their faces under the replacement ID.
- New compacted topic `analysis.face_proposals.v1`, keyed by the proposal ID (`prop:<n>`), with `FaceProposal`: merge, possible match, seed and confirm-link suggestions with their state. The portal decides them with `portal.face_actions.v1` ACCEPT or REJECT.
- `Person.defined_by_entity_id`: the client entity whose user defined the person, until our team confirms it; readers show such a person to that entity and our team only. `FaceSkips.not_face` and `duplicate`. `Face.frame` is the 0-based index among the frames checked.
- New topic `portal.face_actions.v1` from the client service, kept for good, keyed by the action ID, with `FaceAction` in `proto/securebrand/portal/v1/face_actions.proto`: link, define, merge groups, merge people, move, not a face, unlink, accept, reject and undo. sb-analysis consumes it. Only our admin and team merge people or seed a person from an account. The action ID is the idempotency key.
- Conformance: `conformance.MediaFaces`, `FaceGroup`, `Person` and `FaceAction`, with samples.

## v1.8.0, 20 December 2026

Additions only; every v1.7.2 record is still valid. The owner's D-098 ("Yes but not delete the posts and their data just delete the personal information"), with D-097 (erasure includes face data).

- `lifecycle.erasure.v1` is active (it was dormant) and compacted, keyed by the subject; records are kept for good so a restore from a backup erases the same data again. The client service sends them once our admin or team accepts a person's request.
- `Erasure` gains `scope` (`ErasureScope`, only `ERASURE_SCOPE_PERSONAL_DATA`) and `replacement_id` (`<platform>:account:erased:<random>`, the same in every service).
  - Deleted: the account's profile fields, profile pictures and banners with their analysis, faces (crops, vectors, links to groups and people), the person record, and labels or notes about them; nothing new of that kind is stored later.
  - Kept: posts, comments, replies, media, metrics and their analysis, text as written, with the subject's ID replaced by `replacement_id`; later content by the subject gets the same replacement.
  - A person known only by face is `person:<n>`, with no platform and no replacement.
- Conformance: `conformance.Erasure`, with a sample.

## v1.7.2, 20 December 2026

Comments only; no field or type changes, so the wire format and every registered schema are the same as v1.7.0. Agreed with the analysis session so that readers that drop tombstones, such as the platform's ClickHouse writer, see a term end.

- `DiscoveredKeyword`: just before its tombstone, a term goes out once more with `pinned` false and `expires_at` equal to `decided_at`, the time it ended. A term is live while `expires_at` is unset (pinned) or in the future.
- `DISCOVERY_SOURCE_PINNED` only while pinned. Once unpinned, a term a pin added takes its source from its form: entity, hashtag or phrase.

## v1.7.1, 20 December 2026

Comments only; no field or type changes, so the wire format and every registered schema are the same as v1.7.0. The owner's D-095 (no cap per group, 5 matched items in total with no window, 45-day expiry) made two v1.7.0 comments out of date.

- `DiscoveredKeyword`: a tombstone now means the term expired (45 days with no new matched item), was blocked, was rejected at its recheck, or moved to another group. "Out of its group's top 20" no longer applies; an emergency cap, if one is ever set, would end terms too.
- `DiscoveryEvidence`: `items`, `authors` and `sources` are all-time totals (authors and sources are sums of the daily distinct counts), not the last 7 days. `trend` is unchanged: today's count over the 7-day average.

## v1.7.0, 20 December 2026

Additions only; every v1.6.0 record is still valid. The analysis session's design for the owner's "why isnt it dynamic and expandable as the platform might find new keywords during it work" (D-094, REQ-027).

- New compacted topic `analysis.discovered_keywords.v1`, keyed by the term's keyword ID, with `DiscoveredKeyword`: a search term analysis found in items matched to a keyword group and a model accepted. A tombstone means the term stopped being active (expired, blocked, or out of its group's top 20).
  - Its `keyword_id` is `contracts.KeywordID(group, language, spelling)`, like a variant's, so matches made with it report that ID.
  - `source` (`DiscoverySource`: hashtag, phrase, rising, entity, or pinned by a person), `score` 0 to 1, `ambiguous`, `pinned`, `expires_at` (unset when pinned), `evidence` (`DiscoveryEvidence`: items, authors, sources and trend over 7 days), `version` (keep the highest).
  - The owner's list and its variants stay on `analysis.keyword_variants.v1`; discovered terms never change them.
- Conformance: `conformance.DiscoveredKeyword`, with a synthetic sample.

## v1.6.0, 20 December 2026

Additions only; every v1.5.0 record is still valid. The analysis session's proposal for the owner's "read the loud comments" (D-093): the AI always reads the top comments of each post and every comment that names a tracked entity, then samples the rest.

- `ItemAnalysis.read_reason` (39): why the item was read: `post`, `brand`, `top`, `sample` or `hot`. Empty for items read before v1.6.0.
- Conformance accepts an empty reason or one of those five.

## v1.5.0, 20 December 2026

Helpers only; no schema change. The analysis session found that "without a group, the term is its own group" (v1.4.0) gives an invalid `KeywordID` for any term that isn't one ASCII word, which is most of the Arabic and Kurdish list.

- `contracts.KeywordGroup(term)`: the group for a keyword-list line without one, the same in every service.
  - An ASCII term becomes a slug ("Zain Iraq" → `zain-iraq`).
  - Any other term becomes `k-` and 12 hex digits of the SHA-256 of its fold.
  - A group given in the list goes through it too ("Baghdad" → `baghdad`).
- `contracts.ParseKeywordLine(line)`: reads one `keywords.tsv` line (`term<TAB>language[<TAB>group]`), skips blank and `#` lines, and returns a group that always makes a valid `KeywordID`.

## v1.4.0, 20 December 2026

Additions only; every v1.3.0 record is still valid. The analysis session's proposal for the owner's "show how each match was found" (D-092), which arrived after v1.3.0 was out.

- `TopicMatch` (topic ID, score 0 to 1, `matched_by`: keyword, ai or embedding), used by:
  - `ItemAnalysis.topic_matches` (38);
  - `CandidateScore.topic_matches` (10).
- `EntityMention.matched_by` and `match_score` (7, 8): how a mention was found and how sure it is.
- `MediaAnalysis.author_id`, `author_handle` and `author_name` (25 to 27): the author of the item holding the file, when it isn't the account (a comment's image).
- `KeywordVariant.script` (arabic or latin), `confidence` (0 to 1) and `ambiguous` (5 to 7), and `VARIANT_KIND_OTHER`.
- `KeywordVariants.version` and `generated_at` (9, 10): keep the highest version per keyword.
- `CandidateScore.candidate_event_id`, `band` (high, medium, low), `matched_entity_ids` and `inputs` (name, bio, evidence, posts) (8, 9, 11, 12).
- Checks for all of them: known values, scores within 0 to 1, a mention's score needs `matched_by`, a media author must be an account ID. The samples carry the new fields.
- The keyword list may have an optional third column, the group: `term<TAB>language<TAB>group`. Without it the term is its own group.

## v1.3.0, 20 December 2026

Additions only; every v1.2.0 record is still valid. From the owner's 20 Dec decisions (D-092: real names instead of codes, every kind of discovery on) and the analysis session's plan for them.

- Names on analysis results:
  - `ItemAnalysis.author_handle`, `author_name`, `account_handle` and `account_name` (34 to 37);
  - `MediaAnalysis.account_handle` and `account_name` (23, 24);
  - `AuthorFlag.author_handle` and `author_name` (8, 9).
  They hold the handle and display name the analysed content record carried (`AccountRef.handle` and `display_name`), and stay empty when the platform hid the author.
- `KeywordVariants` and `KeywordVariant`, on the new compacted topic `analysis.keyword_variants.v1`, keyed by the source keyword's ID:
  - analysis's variants of each keyword on the shared list: dialect, Arabizi (`ar-Latn`), nickname, misspelling, Kurdish (`ckb`, `kmr`) and hashtag (`VariantKind`);
  - each variant's own `contracts.KeywordID`, made with the source keyword's group;
  - a removed keyword is a tombstone.
- `CandidateScore`, on the new compacted topic `analysis.candidate_score.v1`, keyed as the candidate is (target platform and account reference). It carries analysis's `Relevance` for a discovery candidate and the topics the account is closest to. Collectors order their checks by it and drop nothing.
- New checks `conformance.KeywordVariants` and `conformance.CandidateScore`, each with a synthetic sample:
  - IDs must be `KeywordID`'s;
  - variants need a kind and a known language, and must differ from the keyword and from each other;
  - a score's account must be on its target platform, and it needs relevance and provenance.
- The shared keyword list lives with the platform: one `term<TAB>language` per line, delivered to each service as the Secret `keyword-list` (key `keywords.tsv`) from the owner's GitHub secret. It is never kept in a repository.

## v1.2.0, 6 November 2026

Conformance only; no schema change. Asked for by the analysis session for its contract adoption (REQ-022).

- New checks: `conformance.MediaProcessed`, `MediaDeleted`, `MediaAnalysis`, `AuthorFlag` and `TopicUpdate`. Every published message type now has one.
  - Acknowledgements need a registered consumer, a status, and a reason code unless processed.
  - Deletions need a reason.
  - Media analysis checks its media ID, owner and account, needs a type, wants a transcript's language and source, and requires provenance.
  - Author flags need an account ID and a known bot level.
  - Topic updates must sit under their parent, a merged topic must name another topic, and the status must be known.
- Synthetic samples for each of the five.

## v1.1.0, 6 November 2026

Additions only; every v1.0.0 record is still valid. From the Instagram discovery session's plan (its C1, C2 and K2), decided by the master (D-025, D-027).

- `discovery.v1.Source.SOURCE_LOCATION_PAGE` (18): an account found on a place's page.
- `discovery.v1.Evidence.content_time` (9, a `content.v1.Time`): when the matching post or comment was made. The estimate rule (D-013) applies, and conformance checks it.
- `contracts.KeywordID(group, language, spelling)` and `contracts.FoldKeyword`: one ID per keyword in every service, `<group>:<language>:<folded spelling>`, with no central counter, computed from the keyword list's stored spelling. `FoldKeyword` is the fold fbs and igs already share (their `Normalize`), so IDs agree with what they match. Conformance checks `Evidence.keyword_id` against it.
- `conformance.Options.Canary`: allows the `CAPPED` outcome in production while a collector's canary runs (owner D-012). Nothing else changes.
- `created_in_country`: TikTok's web answers don't carry the post's country after all (tks measured 0 of 584 posts on 5 and 6 Nov), so tks leaves it unset. The field stays for platforms that give it. README, field matrix, the field's comment and the TikTok post sample corrected. No schema change.

## v1.0.0, 6 November 2026

Approved by the owner (decision D-016). The content of draft v0.2, unchanged, plus `contracts.Version` (`"1.0.0"`), the value collectors put in the `sb-contract` header. From here on, fields are only added; CI checks every change against this tag.

## v0.2.0 (draft), 6 November 2026

The changes from every session's review of v0.1 (REQ-012 to REQ-016: analysis, fbs, igs, tks, yts) and the owner's decisions D-013 to D-015. Nothing is registered yet; the owner approves the result as v1.0.0.

**Rules**
- Estimates (owner D-013): counts carry the full number with `exactness` as the estimate mark ("1.2K" → 1200, ROUNDED); a relative time is the start of its unit, and for days, weeks, months and years 00:00 Iraq time ("a week ago" read on 6 Nov → 30 Oct, 00:00 Iraq time), with `precision` as the mark. Conformance checks both, and a count with a value must say its exactness.
- `COUNT_EXACTNESS_ROUNDED` means "approximate", not "lower bound" (tks).
- Availability, one rule: DELETED only when the platform says so, or a comment is absent from a complete re-read; PRIVATE when it says private; UNAVAILABLE otherwise, with the platform's code or text (tks, yts).
- `scope` is the registry's decision, not the account's state; new `COLLECTION_SCOPE_NOT_MONITORED` for accounts known only from content (yts, tks).
- `exit_country` is where the platform placed the reader, on every event (tks).
- The playlist entity kind is `playlist` everywhere (tks, yts).
- A time worked out from an ID gets the ID's precision (igs); unknown flags stay unset (igs, tks, fbs).
- Official-API data never reaches `content.*` (yts).

**New fields**
- `Post.account` (the account as seen with the post; analysis) and `Post.author` (when it isn't the account; fbs).
- `Comment.url` (fbs, yts).
- `VideoInfo.live_started_at`, `live_ended_at` (yts).
- `CaptionTrack.source` (uploader, platform speech-to-text, machine translation), replacing `auto_generated` (tks).
- `Media.bitrate_bps` (tks).
- `Audio.status` (tks).
- `MediaReady.attempt` and `MediaProcessed.reason`; `delete_after` at least 24 hours after `stored_at`, 72 hours by default; consumer names in the registry (`sb-analysis`) (analysis).
- `OUTCOME_EXCLUDED` on `Candidate` (tks).
- `JobCoverage.job_count`, for hourly roll-ups (yts).
- Media may belong to a playlist (`owner_kind = playlist`; igs).

**New package:** `securebrand.analysis.v1` (ItemAnalysis, MediaAnalysis, AuthorFlag, TopicUpdate), ported from sb-analysis and revised once before its first registration: contract IDs, platform codes as text, the analysed item's version, routing for the alert engine. Its four topics are in `registry/topics.yaml`.

**Registries:** `media_owner_kinds` and `consumers` in `platforms.yaml`; the analysis topics; extras keys added (`ig.latest_story_at`, `ig.threads_badge`, `yt.family_safe`, `yt.tier`, `yt.added_by`, `yt.added_reason`) and removed where a shared field holds them (`tt.status_code`, `tt.category_code`, `yt.member_badge`, `yt.live_status_raw`).

**Field matrix:** every column corrected by its collector's review. TikTok serves subtitles; YouTube withholds caption tracks logged out.

**Conformance:** new checks for estimates, media lifetime, consumers, media owners, `Post.account`, playlists and analysis results; 21 rule-breaking cases now, each rejected; samples for a playlist and an analysis result.

## v0.1.0 (draft), 6 November 2026

First draft, for every session's review and the owner's approval of v1.0.0.

- `securebrand.content.v1`: Envelope, Provenance, Time, Count, Engagement, Text and TextSpan, AccountRef, Link, Location, Status, Relevance and MediaRef. Entities: Account, AccountSnapshot, Post, Comment, Metrics, Media, Audio and Playlist. LiveChatMessage and Transcript are reserved.
- `securebrand.media.v1`: MediaReady, MediaProcessed, MediaDeleted.
- `securebrand.discovery.v1`: Candidate.
- `securebrand.coverage.v1`: JobCoverage.
- `securebrand.registry.v1`: AccountRequest.
- `securebrand.lifecycle.v1`: Erasure (dormant).
- Registries: platforms (four active, six reserved), topics, documented extras.
- The conformance checks and synthetic samples, with tests.
- Replaces the two incompatible drafts named `securebrand.content.v1` (analysis's `ContentItem`; igs's per-entity messages), and supersedes the `securebrand.common.v1` media and job messages that igs and tks define with different field numbers.
