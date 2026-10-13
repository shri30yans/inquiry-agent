package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var knowledgeKinds = map[string]bool{"faq": true, "policy": true, "pricing": true, "product": true, "service": true, "hours": true, "other": true}
var errKnowledgeDraftOnly = errors.New("only draft knowledge can be edited; create a new version to change a published fact")
var errKnowledgePublishDraftOnly = errors.New("only a draft can be published")
var errKnowledgeExpired = errors.New("expired knowledge cannot be published; update its expiration date first")

type knowledgeItem struct {
	ID           string     `json:"id"`
	SeriesID     string     `json:"series_id"`
	Version      int        `json:"version"`
	SupersedesID *string    `json:"supersedes_id"`
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	SourceLabel  string     `json:"source_label"`
	SourceURL    string     `json:"source_url"`
	Tags         []string   `json:"tags"`
	Status       string     `json:"status"`
	ApprovedBy   *string    `json:"approved_by"`
	ApprovedAt   *time.Time `json:"approved_at"`
	ExpiresAt    *time.Time `json:"expires_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

const knowledgeSelect = `SELECT id::text,series_id::text,version,supersedes_id::text,kind,title,body,source_label,source_url,tags,status,approved_by::text,approved_at,expires_at,created_at,updated_at FROM knowledge_items`

func scanKnowledge(row interface{ Scan(...any) error }, item *knowledgeItem) error {
	return row.Scan(&item.ID, &item.SeriesID, &item.Version, &item.SupersedesID, &item.Kind, &item.Title, &item.Body, &item.SourceLabel, &item.SourceURL, &item.Tags, &item.Status, &item.ApprovedBy, &item.ApprovedAt, &item.ExpiresAt, &item.CreatedAt, &item.UpdatedAt)
}

func (s *Server) knowledge(w http.ResponseWriter, r *http.Request, org string) {
	rows, err := s.q.Query(r.Context(), knowledgeSelect+` WHERE org_id=$1::uuid ORDER BY CASE status WHEN 'draft' THEN 0 WHEN 'published' THEN 1 ELSE 2 END,updated_at DESC,series_id,version DESC`, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer rows.Close()
	items := make([]knowledgeItem, 0)
	for rows.Next() {
		var item knowledgeItem
		if err := scanKnowledge(rows, &item); err != nil {
			s.serverError(w, r, err)
			return
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	role, member := principal(r).RoleIn(org)
	writeJSON(w, http.StatusOK, knowledgeListResponse{Items: items, CanManage: member && role.IsAdmin()})
}

type saveKnowledgeInput struct {
	SupersedesID string     `json:"supersedes_id"`
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	SourceLabel  string     `json:"source_label"`
	SourceURL    string     `json:"source_url"`
	Tags         []string   `json:"tags"`
	ExpiresAt    *time.Time `json:"expires_at"`
}

func (in *saveKnowledgeInput) normalize() error {
	in.SupersedesID = strings.TrimSpace(in.SupersedesID)
	in.Kind = strings.TrimSpace(in.Kind)
	in.Title = strings.TrimSpace(in.Title)
	in.Body = strings.TrimSpace(in.Body)
	in.SourceLabel = strings.TrimSpace(in.SourceLabel)
	in.SourceURL = strings.TrimSpace(in.SourceURL)
	if in.Kind == "" {
		in.Kind = "faq"
	}
	if !knowledgeKinds[in.Kind] {
		return errors.New("choose a supported knowledge type")
	}
	if utf8.RuneCountInString(in.Title) < 1 || utf8.RuneCountInString(in.Title) > 200 || utf8.RuneCountInString(in.Body) < 1 || utf8.RuneCountInString(in.Body) > 12000 {
		return errors.New("title must be up to 200 characters and the answer up to 12000 characters")
	}
	if utf8.RuneCountInString(in.SourceLabel) > 160 || len(in.SourceURL) > 2000 {
		return errors.New("source label or URL is too long")
	}
	if in.SourceURL != "" {
		parsed, err := url.ParseRequestURI(in.SourceURL)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" {
			return errors.New("source URL must be a complete HTTP or HTTPS link")
		}
	}
	if in.SupersedesID != "" && ids.Validate(in.SupersedesID) != nil {
		return errors.New("invalid previous version id")
	}
	tags := make([]string, 0, len(in.Tags))
	seen := map[string]bool{}
	for _, tag := range in.Tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if utf8.RuneCountInString(tag) > 40 {
			return errors.New("each tag must be 40 characters or fewer")
		}
		key := strings.ToLower(tag)
		if !seen[key] {
			seen[key] = true
			tags = append(tags, tag)
		}
	}
	if len(tags) > 20 {
		return errors.New("use no more than 20 tags")
	}
	in.Tags = tags
	return nil
}

func (s *Server) createKnowledge(w http.ResponseWriter, r *http.Request, org string) {
	var in saveKnowledgeInput
	if !decodeRequest(w, r, &in, "invalid knowledge item") {
		return
	}
	if err := in.normalize(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var itemID string
	err := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		seriesID, version := "", 1
		if in.SupersedesID != "" {
			if err := tx.QueryRow(ctx, `SELECT series_id::text,version+1 FROM knowledge_items WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, in.SupersedesID, org).Scan(&seriesID, &version); err != nil {
				return err
			}
		}
		err := tx.QueryRow(ctx, `INSERT INTO knowledge_items(org_id,series_id,version,supersedes_id,kind,title,body,source_label,source_url,tags,expires_at,created_by) VALUES($1::uuid,COALESCE(NULLIF($2,'')::uuid,gen_random_uuid()),$3,NULLIF($4,'')::uuid,$5,$6,$7,$8,$9,$10,$11,NULLIF($12,'')::uuid) RETURNING id::text`, org, seriesID, version, in.SupersedesID, in.Kind, in.Title, in.Body, in.SourceLabel, in.SourceURL, in.Tags, in.ExpiresAt, principal(r).UserID).Scan(&itemID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO knowledge_events(org_id,item_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'created',$4::jsonb)`, org, itemID, principal(r).UserID, `{"version":`+jsonNumber(version)+`}`)
		return err
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "previous knowledge version not found")
			return
		}
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			writeError(w, http.StatusConflict, "another draft already exists for this version")
			return
		}
		s.serverError(w, r, err)
		return
	}
	s.writeKnowledge(w, r, org, itemID, http.StatusCreated)
}

func jsonNumber(value int) string { body, _ := json.Marshal(value); return string(body) }

func (s *Server) updateKnowledge(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid knowledge item id")
		return
	}
	var in saveKnowledgeInput
	if !decodeRequest(w, r, &in, "invalid knowledge update") {
		return
	}
	if in.SupersedesID != "" {
		writeError(w, http.StatusBadRequest, "a draft cannot change its version parent")
		return
	}
	if err := in.normalize(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	err := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM knowledge_items WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&status); err != nil {
			return err
		}
		if status != "draft" {
			return errKnowledgeDraftOnly
		}
		if _, err := tx.Exec(ctx, `UPDATE knowledge_items SET kind=$3,title=$4,body=$5,source_label=$6,source_url=$7,tags=$8,expires_at=$9 WHERE id=$1::uuid AND org_id=$2::uuid`, id, org, in.Kind, in.Title, in.Body, in.SourceLabel, in.SourceURL, in.Tags, in.ExpiresAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO knowledge_events(org_id,item_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'edited','{}'::jsonb)`, org, id, principal(r).UserID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "knowledge item not found")
		return
	}
	if err != nil {
		if errors.Is(err, errKnowledgeDraftOnly) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		s.serverError(w, r, err)
		return
	}
	s.writeKnowledge(w, r, org, id, http.StatusOK)
}

func (s *Server) publishKnowledge(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid knowledge item id")
		return
	}
	err := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		var seriesID, status string
		var expired bool
		if err := tx.QueryRow(ctx, `SELECT series_id::text,status,(expires_at IS NOT NULL AND expires_at<=now()) FROM knowledge_items WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&seriesID, &status, &expired); err != nil {
			return err
		}
		if status != "draft" {
			return errKnowledgePublishDraftOnly
		}
		if expired {
			return errKnowledgeExpired
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, seriesID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `UPDATE knowledge_items SET status='archived' WHERE org_id=$1::uuid AND series_id=$2::uuid AND status='published' AND id<>$3::uuid RETURNING id::text`, org, seriesID, id)
		if err != nil {
			return err
		}
		previousIDs := make([]string, 0)
		for rows.Next() {
			var previousID string
			if err := rows.Scan(&previousID); err != nil {
				rows.Close()
				return err
			}
			previousIDs = append(previousIDs, previousID)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, previousID := range previousIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO knowledge_events(org_id,item_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'superseded',jsonb_build_object('by',$4::text))`, org, previousID, principal(r).UserID, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE knowledge_items SET status='published',approved_by=$3::uuid,approved_at=now() WHERE id=$1::uuid AND org_id=$2::uuid`, id, org, principal(r).UserID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO knowledge_events(org_id,item_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,$3::uuid,'published',jsonb_build_object('version',(SELECT version FROM knowledge_items WHERE id=$2::uuid)))`, org, id, principal(r).UserID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "knowledge item not found")
		return
	}
	if err != nil {
		if errors.Is(err, errKnowledgePublishDraftOnly) || errors.Is(err, errKnowledgeExpired) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			writeError(w, http.StatusConflict, "another knowledge version was published at the same time; reload and try again")
			return
		}
		s.serverError(w, r, err)
		return
	}
	s.writeKnowledge(w, r, org, id, http.StatusOK)
}

func (s *Server) archiveKnowledge(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid knowledge item id")
		return
	}
	err := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		result, err := tx.Exec(ctx, `UPDATE knowledge_items SET status='archived' WHERE id=$1::uuid AND org_id=$2::uuid AND status IN ('draft','published')`, id, org)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		_, err = tx.Exec(ctx, `INSERT INTO knowledge_events(org_id,item_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'archived','{}'::jsonb)`, org, id, principal(r).UserID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "active knowledge item not found")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) writeKnowledge(w http.ResponseWriter, r *http.Request, org, id string, status int) {
	var item knowledgeItem
	if err := scanKnowledge(s.q.QueryRow(r.Context(), knowledgeSelect+` WHERE org_id=$1::uuid AND id=$2::uuid`, org, id), &item); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "knowledge item not found")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, status, item)
}
