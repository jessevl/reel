// @file 001_schema.go
// @description Migration 001: Reel's collections (docs/architecture.md, "Data") and the fields the users collection needs.
// Used by: the migration runner, every package that reads the library. Idempotent; there is no down migration.
//
// Why these choices:
//   - Ids are PocketBase's own (15 random characters). Code that inserts with SQL makes them with store.NewID.
//   - API rules are nil (superuser only). The browser talks to /v1, whose handlers scope per-person rows by user.
//   - Column names are snake_case; queries are plain SQL through dbx with bound parameters.
//   - PocketBase cannot express SQL defaults: code sets added_at, updated_at and the like itself.
//   - Timestamps are text ("YYYY-MM-DD HH:MM:SS", UTC) because queries compare them as strings; air dates are
//     "YYYY-MM-DD".
//   - The library (titles, seasons, episodes, files) is shared by the household; progress, watchlist and dismissed
//     are per person. There are no roles beyond admin: everyone in the household may add and remove titles.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunSchema, nil)
}

// PocketBase limits a text field to 5000 characters unless Max says otherwise; the default here is generous, because
// overviews and release names come from outside, and the long ones (content, favicons) are set explicitly.
const textMax = 100_000

func text(name string) *core.TextField { return &core.TextField{Name: name, Max: textMax} }
func req(name string) *core.TextField {
	return &core.TextField{Name: name, Required: true, Max: textMax}
}
func boolean(name string) *core.BoolField {
	return &core.BoolField{Name: name}
}
func integer(name string) *core.NumberField { return &core.NumberField{Name: name, OnlyInt: true} }
func real(name string) *core.NumberField    { return &core.NumberField{Name: name} }
func jsonf(name string) *core.JSONField     { return &core.JSONField{Name: name, MaxSize: 5 << 20} }

// rel is a single relation. cascade mirrors ON DELETE CASCADE; a required relation without it blocks the delete of
// its target, as a NOT NULL foreign key without cascade did.
func rel(name, targetName string, required, cascade bool) *core.RelationField {
	return &core.RelationField{Name: name, CollectionId: targetName, Required: required, CascadeDelete: cascade, MaxSelect: 1}
}

type spec struct {
	name    string
	fields  []core.Field
	indexes []index
}

type index struct {
	name, columns, where string
	unique               bool
}

func newCollection(s spec) *core.Collection {
	c := core.NewBaseCollection(s.name)
	c.Fields.Add(s.fields...)
	for _, i := range s.indexes {
		c.AddIndex(i.name, i.unique, i.columns, i.where)
	}
	// All rules stay nil: superusers only.
	return c
}

// RunSchema applies migration 001; it is idempotent (the test runs it twice).
func RunSchema(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	if err := prepareUsers(app, users); err != nil {
		return err
	}
	ids := map[string]string{"users": users.Id}
	for _, s := range specs() {
		existing, err := app.FindCollectionByNameOrId(s.name)
		if err == nil {
			ids[s.name] = existing.Id
			continue
		}
		c := newCollection(s)
		for _, f := range c.Fields {
			if r, ok := f.(*core.RelationField); ok {
				r.CollectionId = ids[r.CollectionId]
			}
		}
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create collection %s: %w", s.name, err)
		}
		ids[s.name] = c.Id
	}
	return nil
}

// prepareUsers turns PocketBase's stock users collection into Reel's: no sign-up, no self service, an admin flag
// and the hidden owner mark of Yard's accounts contract. Sign-in stays open to every account (authRule ""), the rest is superusers only.
func prepareUsers(app core.App, users *core.Collection) error {
	changed := false
	if users.Fields.GetByName("admin") == nil {
		changed = true
		users.Fields.Add(
			// owner marks the first user (accounts contract) and is hidden from every API.
			boolean("admin"),
			&core.BoolField{Name: "owner", Hidden: true},
			text("last_login_at"),
		)
	}
	empty := ""
	want := [5]*string{nil, nil, nil, nil, nil}
	got := [5]*string{users.ListRule, users.ViewRule, users.CreateRule, users.UpdateRule, users.DeleteRule}
	if got != want || users.AuthRule == nil || *users.AuthRule != empty || users.ManageRule != nil {
		changed = true
		users.ListRule, users.ViewRule, users.CreateRule, users.UpdateRule, users.DeleteRule = nil, nil, nil, nil, nil
		users.ManageRule = nil
		users.AuthRule = &empty
	}
	if !changed {
		return nil
	}
	if err := app.Save(users); err != nil {
		return fmt.Errorf("prepare users: %w", err)
	}
	return nil
}

// specs lists the collections in creation order; relations name their target, RunSchema swaps in its id.
func specs() []spec {
	u := "users"
	sel := func(name string, required bool, values ...string) *core.SelectField {
		return &core.SelectField{Name: name, Required: required, MaxSelect: 1, Values: values}
	}
	return []spec{
		{name: "settings", fields: []core.Field{
			req("key"), jsonf("value"), text("scope"),
		}, indexes: []index{{name: "idx_settings_scope_key", columns: "scope, key", unique: true}}},

		// Quality profiles (internal/decide): what to download and when to stop upgrading.
		{name: "profiles", fields: []core.Field{
			req("name"), text("slug"), jsonf("qualities"), text("cutoff"), jsonf("sizes"), jsonf("required"), jsonf("blocked"),
			jsonf("languages"), jsonf("preferred"), boolean("upgrades"), integer("min_age_minutes"), boolean("is_default"),
		}, indexes: []index{{name: "idx_profiles_slug", columns: "slug", unique: true, where: "slug != ''"}}},

		// A series or a film. tmdb_id is the identity; folder is relative to the library root of its kind.
		{name: "titles", fields: []core.Field{
			sel("kind", true, "series", "film"), integer("tmdb_id"), text("imdb_id"), integer("tvdb_id"),
			req("title"), text("original_title"), text("original_language"), text("sort_title"), integer("year"),
			text("overview"), text("tagline"), text("status"), jsonf("genres"), integer("runtime"), text("certification"),
			jsonf("networks"), real("rating"), integer("votes"), text("poster"), text("backdrop"), text("logo"),
			text("first_air"), text("last_air"), text("next_air"), text("release_date"), text("digital_release"),
			jsonf("aliases"), jsonf("extra"),
			boolean("following"), rel("profile_id", "profiles", false, false), text("folder"),
			sel("match", false, "matched", "needs_match"), jsonf("match_guesses"),
			rel("added_by", u, false, false), text("added_at"), text("refreshed_at"), text("searched_at"),
		}, indexes: []index{
			{name: "idx_titles_kind_tmdb", columns: "kind, tmdb_id", unique: true, where: "tmdb_id > 0"},
			{name: "idx_titles_folder", columns: "kind, folder", unique: true, where: "folder != ''"},
			{name: "idx_titles_sort", columns: "sort_title"},
		}},

		{name: "seasons", fields: []core.Field{
			rel("title_id", "titles", true, true), integer("number"), text("name"), text("overview"), text("poster"),
			text("air_date"), integer("episode_count"), boolean("following"),
		}, indexes: []index{{name: "idx_seasons_title_number", columns: "title_id, number", unique: true}}},

		// A file on disk: an episode file (one or more episodes point at it) or a film's file.
		{name: "files", fields: []core.Field{
			rel("title_id", "titles", true, true), req("path"), integer("size"), text("quality"), integer("revision"),
			text("release_group"), text("release_name"), text("edition"), jsonf("media_info"), jsonf("subtitles"),
			text("added_at"), text("probed_at"), text("subs_searched_at"),
		}, indexes: []index{{name: "idx_files_path", columns: "path", unique: true}, {name: "idx_files_title", columns: "title_id"}}},

		{name: "episodes", fields: []core.Field{
			rel("title_id", "titles", true, true), integer("season"), integer("number"), integer("absolute"),
			text("name"), text("overview"), text("air_date"), text("air_at"), integer("runtime"), text("still"),
			boolean("following"), rel("file_id", "files", false, false), text("searched_at"),
		}, indexes: []index{
			{name: "idx_episodes_title_se", columns: "title_id, season, number", unique: true},
			{name: "idx_episodes_air", columns: "air_date"},
			{name: "idx_episodes_file", columns: "file_id"},
		}},

		// Newznab indexers. api_key is sealed with SECRET_KEY (config.Secrets, the kit's secretbox).
		{name: "indexers", fields: []core.Field{
			req("name"), req("url"), text("api_path"), text("api_key"), jsonf("series_cats"), jsonf("film_cats"),
			jsonf("caps"), integer("priority"), boolean("enabled"), integer("daily_api_limit"), integer("daily_grab_limit"),
			text("failing_since"), text("last_error"), text("disabled_until"), text("rss_seen_at"),
		}},

		{name: "indexer_usage", fields: []core.Field{
			rel("indexer_id", "indexers", true, true), req("day"), integer("api"), integer("grabs"),
		}, indexes: []index{{name: "idx_indexer_usage_day", columns: "indexer_id, day", unique: true}}},

		// A release sent to SABnzbd, from the grab until it is imported or has failed.
		{name: "grabs", fields: []core.Field{
			rel("title_id", "titles", true, true), jsonf("episode_ids"), req("release_name"), text("guid"),
			jsonf("release"), rel("indexer_id", "indexers", false, false), text("indexer_name"), text("nzo_id"),
			sel("state", true, "queued", "downloading", "importing", "imported", "failed", "removed"),
			real("progress"), integer("size"), integer("eta_seconds"), text("error"), text("storage"), text("trigger"),
			text("grabbed_at"), text("finished_at"), text("quality"),
		}, indexes: []index{{name: "idx_grabs_state", columns: "state"}, {name: "idx_grabs_nzo", columns: "nzo_id"}}},

		{name: "blocklist", fields: []core.Field{
			rel("title_id", "titles", false, true), text("guid"), req("release_name"), text("indexer_name"),
			text("reason"), text("at"),
		}, indexes: []index{{name: "idx_blocklist_guid", columns: "guid"}, {name: "idx_blocklist_name", columns: "release_name"}}},

		// What happened to the library, for Activity: grabbed, imported, failed, upgraded, deleted, renamed, subtitles.
		{name: "history", fields: []core.Field{
			rel("title_id", "titles", false, true), jsonf("episode_ids"), req("event"), text("message"), jsonf("data"),
			text("at"),
		}, indexes: []index{{name: "idx_history_at", columns: "at"}}},

		// Per person: where they are in a film or episode. episode_id is empty for films.
		{name: "progress", fields: []core.Field{
			rel("user_id", u, true, true), rel("title_id", "titles", true, true), text("episode_id"),
			real("position"), real("duration"), boolean("finished"), integer("plays"), text("device"), text("updated_at"),
			text("finished_at"),
		}, indexes: []index{
			{name: "idx_progress_user_item", columns: "user_id, title_id, episode_id", unique: true},
			{name: "idx_progress_user_updated", columns: "user_id, updated_at"},
		}},

		// Per person: titles they want to watch that may not be in the library; and titles they never want suggested.
		{name: "watchlist", fields: []core.Field{
			rel("user_id", u, true, true), sel("kind", true, "series", "film"), integer("tmdb_id"), text("title"),
			integer("year"), text("poster"), text("source"), text("added_at"),
		}, indexes: []index{{name: "idx_watchlist_user_item", columns: "user_id, kind, tmdb_id", unique: true}}},

		{name: "dismissed", fields: []core.Field{
			rel("user_id", u, true, true), sel("kind", true, "series", "film"), integer("tmdb_id"), text("at"),
		}, indexes: []index{{name: "idx_dismissed_user_item", columns: "user_id, kind, tmdb_id", unique: true}}},

		// Outside lists (Trakt, TMDB) the household follows; auto_add wants every new item.
		{name: "lists", fields: []core.Field{
			req("name"), sel("source", true, "trakt", "tmdb"), req("ref"), boolean("auto_add"),
			rel("profile_id", "profiles", false, false), jsonf("items"), text("synced_at"), text("error"),
			rel("added_by", u, false, false),
		}},
	}
}
